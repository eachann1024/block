// Command exportshot renders export-theme previews to PNG for eyeballing.
//
//	go run ./cmd/exportshot -out /tmp/shots [-md note.md] [-notitle] [theme ...]
//
// Without -md it writes a built-in note that uses every block kind the export
// supports (plus a generated picture and a missing file) into -out and renders
// that. Without themes it renders all 13.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"block/internal/markdown"
	"block/internal/model"
)

const sample = "# 金铲铲\n\n" +
	"天梯 4 龙是这个版本最稳的上分思路：前期靠三张强化卡攒经济，中期凑齐 4 龙成型，后期用**定制**或者*杰作熔铸*把上限拉满，参考 [攻略站](https://example.com)、`lvl 8`、==重点==、~~旧思路~~。\n\n" +
	"## 天梯 4 龙\n\n### 卡组\n\n" +
	"![三张强化卡：解锁天梯、绝处逢生、经验叠叠](picture.png)\n\n![](picture.png)\n\n" +
	"![对局录像](replay.mp4)\n\n![S14 天梯 4 龙完整运营手册与装备优先级对照表](guide.pdf)\n\n![实战语音复盘](bgm.mp3)\n\n![阵容素材包](assets.zip)\n\n![缺失的截图](missing.png)\n\n![远程示意图](https://example.invalid/x.png)\n\n" +
	"#### 运营节奏\n\n- 前期连败攒钱\n  - 二级要点缩进\n- 中期补齐 4 龙\n\n1. 先拿强化卡\n2. 再补装备\n\n- [x] 开局锁 4 龙\n- [ ] 中期补装备\n\n" +
	"## 核心装备\n\n日炎夜刃及蓝 buff 是阵容的核心装备，优先给主 C。\n\n" +
	"| 装备 | 给谁 | 阶段 |\n| --- | --- | --- |\n| 日炎夜刃 | 主 C | 中期 |\n| 蓝 buff | 主 C | 中期 |\n| 杰作熔铸 | 任意 | 后期 |\n\n" +
	"> 定制或者杰作熔铸，用来提高后期的上限。\n\n" +
	"> [!NOTE]\n> 版本更新后数值可能变化。\n\n> [!TIP]\n> 连败也能攒利息。\n\n> [!IMPORTANT]\n> 4 龙必须同时在场。\n\n> [!WARNING]\n> 别过早升 9 级。\n\n> [!CAUTION]\n> 不要卖掉主 C。\n\n" +
	"---\n\n" +
	"```go\nfunc main() {\n\tfmt.Println(\"4 dragons\")\n}\n```\n\n" +
	"```csv\n阶段,等级,金币\n前期,4,30\n中期,7,50\n```\n\n" +
	"```latex\nE = mc^2\n```\n\n" +
	"```mermaid\ngraph TD\nA(开局强化卡) --> B{经济是否够}\nB -->|够| C[直接拉 8 级]\nB -->|不够| D[连败攒利息]\nC --> E[凑齐 4 龙]\nD --> E\nE --> F[补核心装备]\nF -->|血量告急| D\nF --> G((稳步上分))\n```\n\n" +
	"<div>raw html block</div>\n\n" +
	"###### 小结\n\n后期用定制或者杰作熔铸提高上限。\n"

func writeSample(dir string) string {
	img := image.NewRGBA(image.Rect(0, 0, 960, 540))
	for y := 0; y < 540; y++ {
		for x := 0; x < 960; x++ {
			img.Set(x, y, color.RGBA{uint8(80 + x/8), uint8(60 + y/6), 170, 255})
		}
	}
	f, _ := os.Create(filepath.Join(dir, "picture.png"))
	png.Encode(f, img)
	f.Close()
	os.WriteFile(filepath.Join(dir, "guide.pdf"), make([]byte, 256*1024), 0o644)
	os.WriteFile(filepath.Join(dir, "bgm.mp3"), make([]byte, 3*1024*1024), 0o644)
	os.WriteFile(filepath.Join(dir, "assets.zip"), make([]byte, 48*1024), 0o644)
	path := filepath.Join(dir, "金铲铲.md")
	os.WriteFile(path, []byte(sample), 0o644)
	return path
}

func main() {
	out := flag.String("out", ".", "output directory")
	md := flag.String("md", "", "note to render (default: built-in sample)")
	noTitle := flag.Bool("notitle", false, "hide the title")
	asHTML := flag.Bool("html", false, "also write <theme>.html (HTML export)")
	aiDecoPath := flag.String("aideco", "", "optional JSON file with ExportAIDeco data")
	flag.Parse()
	os.MkdirAll(*out, 0o755)
	var aiDecoData *model.ExportAIDeco
	if *aiDecoPath != "" {
		raw, err := os.ReadFile(*aiDecoPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var d model.ExportAIDeco
		if err := json.Unmarshal(raw, &d); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		aiDecoData = &d
	}
	path := *md
	if path == "" {
		path = writeSample(*out)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	doc := markdown.ParseMarkdown(string(src))
	themes := flag.Args()
	if len(themes) == 0 {
		themes = []string{"mono", "journal", "riso", "press", "poster", "mist", "brief", "ink", "kraft", "neon", "film", "night", "terminal"}
	}
	show := !*noTitle
	for _, th := range themes {
		prefs := model.ExportPreferences{Format: model.ExportPNG, Style: model.ExportTheme(th), ShowTitle: &show, AIDecoData: aiDecoData}
		if *asHTML {
			hp := prefs
			hp.Format = model.ExportHTML
			if data, err := markdown.ExportDocument(doc, path, model.ExportHTML, hp); err == nil {
				name := filepath.Join(*out, th+".html")
				os.WriteFile(name, data, 0o644)
				fmt.Println(name)
			} else {
				fmt.Fprintln(os.Stderr, th, err)
			}
		}
		img, _, _, err := markdown.RenderExportPreview(context.Background(), doc, path, prefs)
		if err != nil {
			fmt.Fprintln(os.Stderr, th, err)
			continue
		}
		name := filepath.Join(*out, th+".png")
		f, _ := os.Create(name)
		png.Encode(f, img)
		f.Close()
		fmt.Println(name)
	}
}
