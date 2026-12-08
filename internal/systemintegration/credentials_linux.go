package systemintegration

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
	secrets "github.com/zalando/go-keyring/secret_service"
)

const (
	secretServiceBusName  = "org.freedesktop.secrets"
	secretServicePrefix   = "org.freedesktop.Secret."
	secretServiceNoPrompt = dbus.ObjectPath("/")
	secretPromptInterface = secretServicePrefix + "Prompt"
	secretPromptCompleted = "Completed"
)

func Secret(ctx context.Context, method, service, account, value string) (string, error) {
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return "", errors.ErrUnsupported
	}
	defer conn.Close()

	api := conn.Object(secretServiceBusName, "/org/freedesktop/secrets")
	attributes := map[string]string{"service": service, "username": account}
	var unlocked, locked []dbus.ObjectPath
	if err := api.CallWithContext(ctx, secretServicePrefix+"Service.SearchItems", 0, attributes).Store(&unlocked, &locked); err != nil {
		return "", err
	}
	if len(locked) > 0 {
		newlyUnlocked, err := unlockSecretObjects(ctx, conn, api, locked)
		if err != nil {
			return "", err
		}
		unlocked = append(unlocked, newlyUnlocked...)
		if len(unlocked) == 0 {
			if err := api.CallWithContext(ctx, secretServicePrefix+"Service.SearchItems", 0, attributes).Store(&unlocked, &locked); err != nil {
				return "", err
			}
			if len(locked) > 0 {
				return "", errors.ErrUnsupported
			}
		}
	}
	if len(unlocked) > 1 {
		return "", errors.ErrUnsupported
	}

	var object dbus.BusObject
	if len(unlocked) > 0 {
		object = conn.Object(secretServiceBusName, unlocked[0])
	} else if method != "host.secrets.set" {
		return "", keyring.ErrNotFound
	}
	if method == "host.secrets.delete" {
		var prompt dbus.ObjectPath
		if err := object.CallWithContext(ctx, secretServicePrefix+"Item.Delete", 0).Store(&prompt); err != nil {
			return "", err
		}
		if prompt != secretServiceNoPrompt {
			if _, err := runSecretPrompt(ctx, conn, prompt); err != nil {
				return "", err
			}
		}
		return "", nil
	}

	var output dbus.Variant
	var session dbus.ObjectPath
	if err := api.CallWithContext(ctx, secretServicePrefix+"Service.OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&output, &session); err != nil {
		return "", err
	}
	if method == "host.secrets.get" {
		var secret secrets.Secret
		if err := object.CallWithContext(ctx, secretServicePrefix+"Item.GetSecret", 0, session).Store(&secret); err != nil {
			return "", err
		}
		return string(secret.Value), nil
	}

	secret := secrets.NewSecret(session, value)
	if object != nil {
		return "", object.CallWithContext(ctx, secretServicePrefix+"Item.SetSecret", 0, secret).Err
	}

	var collection dbus.ObjectPath
	if err := api.CallWithContext(ctx, secretServicePrefix+"Service.ReadAlias", 0, "default").Store(&collection); err != nil {
		return "", err
	}
	if collection == secretServiceNoPrompt {
		return "", errors.ErrUnsupported
	}
	if _, err := unlockSecretObjects(ctx, conn, api, []dbus.ObjectPath{collection}); err != nil {
		return "", err
	}

	props := map[string]dbus.Variant{
		secretServicePrefix + "Item.Attributes": dbus.MakeVariant(attributes),
		secretServicePrefix + "Item.Label":      dbus.MakeVariant(service + " (" + account + ")"),
	}
	var item, prompt dbus.ObjectPath
	if err := conn.Object(secretServiceBusName, collection).CallWithContext(ctx, secretServicePrefix+"Collection.CreateItem", 0, props, secret, true).Store(&item, &prompt); err != nil {
		return "", err
	}
	if prompt != secretServiceNoPrompt {
		result, err := runSecretPrompt(ctx, conn, prompt)
		if err != nil {
			return "", err
		}
		if item == secretServiceNoPrompt {
			_ = result.Store(&item)
		}
	}
	if item == secretServiceNoPrompt {
		return "", errors.ErrUnsupported
	}
	return "", nil
}

func unlockSecretObjects(ctx context.Context, conn *dbus.Conn, api dbus.BusObject, objects []dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	if len(objects) == 0 {
		return nil, nil
	}
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := api.CallWithContext(ctx, secretServicePrefix+"Service.Unlock", 0, objects).Store(&unlocked, &prompt); err != nil {
		return nil, err
	}
	if prompt != secretServiceNoPrompt {
		result, err := runSecretPrompt(ctx, conn, prompt)
		if err != nil {
			return nil, err
		}
		var prompted []dbus.ObjectPath
		if err := result.Store(&prompted); err == nil && len(prompted) > 0 {
			unlocked = append(unlocked, prompted...)
		}
	}
	return unlocked, nil
}

func runSecretPrompt(ctx context.Context, conn *dbus.Conn, promptPath dbus.ObjectPath) (dbus.Variant, error) {
	if promptPath == "" || promptPath == secretServiceNoPrompt {
		return dbus.Variant{}, nil
	}
	matchOpts := []dbus.MatchOption{
		dbus.WithMatchObjectPath(promptPath),
		dbus.WithMatchInterface(secretPromptInterface),
		dbus.WithMatchMember(secretPromptCompleted),
	}
	if err := conn.AddMatchSignal(matchOpts...); err != nil {
		return dbus.Variant{}, err
	}
	defer func() { _ = conn.RemoveMatchSignal(matchOpts...) }()

	signals := make(chan *dbus.Signal, 1)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)

	promptObj := conn.Object(secretServiceBusName, promptPath)
	if err := promptObj.CallWithContext(ctx, secretPromptInterface+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, err
	}

	for {
		select {
		case <-ctx.Done():
			_ = promptObj.Call(secretPromptInterface+".Dismiss", 0).Err
			return dbus.Variant{}, ctx.Err()
		case sig, ok := <-signals:
			if !ok {
				return dbus.Variant{}, errors.New("dbus signal channel closed")
			}
			if sig.Path != promptPath || sig.Name != secretPromptInterface+"."+secretPromptCompleted {
				continue
			}
			if len(sig.Body) < 2 {
				return dbus.Variant{}, errors.New("invalid secret prompt signal")
			}
			dismissed, ok := sig.Body[0].(bool)
			if !ok {
				return dbus.Variant{}, errors.New("invalid secret prompt dismissed flag")
			}
			if dismissed {
				return dbus.Variant{}, fmt.Errorf("secret prompt dismissed: %w", errors.ErrUnsupported)
			}
			result, ok := sig.Body[1].(dbus.Variant)
			if !ok {
				return dbus.Variant{}, errors.New("invalid secret prompt result")
			}
			return result, nil
		}
	}
}
