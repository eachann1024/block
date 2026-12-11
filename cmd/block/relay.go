package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"block/internal/collab"
)

func runRelayCLI(listenAddr, dataDir, domain, adminToken string) int {
	listenAddr = strings.TrimSpace(listenAddr)
	if listenAddr == "" {
		if v := strings.TrimSpace(os.Getenv("BLOCK_LISTEN")); v != "" {
			listenAddr = v
		} else {
			listenAddr = fmt.Sprintf(":%d", collab.DefaultRelayPort)
		}
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		if v := strings.TrimSpace(os.Getenv("BLOCK_DATA")); v != "" {
			dataDir = v
		} else {
			dataDir = "./block-relay-data"
		}
	}
	if strings.TrimSpace(domain) == "" {
		domain = strings.TrimSpace(os.Getenv("BLOCK_DOMAIN"))
	}
	adminToken = strings.TrimSpace(adminToken)
	if adminToken == "" {
		adminToken = strings.TrimSpace(os.Getenv("BLOCK_ADMIN_TOKEN"))
	}
	if adminToken == "" {
		adminToken = loadOrInitRelayAdminToken(dataDir)
	}

	srv, err := collab.NewRelayServer(collab.RelayConfig{
		ListenAddr: listenAddr,
		DataDir:    dataDir,
		Domain:     domain,
		AdminToken: adminToken,
		Mode:       "relay",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化 Block 协同中继服务器失败: %v\n", err)
		return 1
	}
	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动 Block 协同中继服务器失败: %v\n", err)
		return 1
	}

	fmt.Printf("Block 零知识协同中继服务器已启动\n")
	fmt.Printf("  监听地址: %s\n", srv.Addr())
	fmt.Printf("  密文目录: %s\n", dataDir)
	if domain != "" {
		fmt.Printf("  公网域名: %s\n", domain)
	}
	if adminToken != "" {
		fmt.Printf("  管理令牌: %s (也可在 %s 查看)\n", adminToken, filepath.Join(dataDir, "admin-token"))
	}
	fmt.Printf("  健康检查: http://127.0.0.1:%d/health\n", srv.Port())

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	fmt.Println("\n正在关闭 Block 协同中继服务器并保存密文快照...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Stop(ctx)
	return 0
}

func loadOrInitRelayAdminToken(dataDir string) string {
	_ = os.MkdirAll(dataDir, 0o700)
	tokPath := filepath.Join(dataDir, "admin-token")
	if raw, err := os.ReadFile(tokPath); err == nil {
		if tok := strings.TrimSpace(string(raw)); tok != "" {
			return tok
		}
	}
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return ""
	}
	tok := "blk_adm_" + hex.EncodeToString(buf[:])
	_ = os.WriteFile(tokPath, []byte(tok+"\n"), 0o600)
	return tok
}

func portFromAddr(addr string) int {
	if idx := strings.LastIndexByte(addr, ':'); idx >= 0 {
		p := 0
		for _, r := range addr[idx+1:] {
			if r >= '0' && r <= '9' {
				p = p*10 + int(r-'0')
			}
		}
		if p > 0 {
			return p
		}
	}
	return collab.DefaultRelayPort
}
