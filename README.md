# mygolite

mygolite 是 [MyGo](https://github.com/egoist/mygo) 的精简分支，用于开发原生桌面文本编辑器。

本分支保留了 MyGo 的窗口管理、声明式 UI 和 GPU 渲染，新增实时 Markdown 编辑器 [`ui/livemd`](ui/livemd)。主要改动集中在输入延迟、编辑动画和大文档布局。

项目处于早期开发阶段，主要在 macOS 上开发和测试，API 尚未稳定。

## Markdown 编辑器

`livemd.Document` 直接存储 Markdown 源文本。编辑器根据光标位置显示或隐藏语法标记，排版过程不修改文档。调用 `Document.Text()` 即可获取当前源码，未编辑的部分逐字节保留。

目前支持标题、粗体、斜体、删除线、行内代码、链接、列表、待办框、引用、代码块、分隔线、表格和独占一行的图片的实时渲染。表格仅支持显示，编辑时切换为源文本。

### 布局与渲染

编辑器将每个源文本行映射为虚拟列表中的一项。对于自动换行后跨越多个屏幕的长段落，编辑器优先排版可视区域附近的文本，待输入暂停后再完成其余布局。

光标的逻辑位置随输入事件立即更新。光标移动、语法标记显隐引起的文本位移及视口跟随光标的滚动使用同一套[弹簧动画](ui/livemd/motion.go)。连续输入时，动画从当前位置和速度过渡到新目标。

`Motion.Settle` 控制位移达到目标距离 95% 所需的时间，默认为 180 ms。编辑器遵循系统的“减弱动态效果”设置。

## 快速开始

需要 [Go](https://go.dev/dl/) 1.27.3 或更高版本。在仓库根目录运行[示例程序](ui/livemd/demo)。

```sh
go run ./ui/livemd/demo              # 加载内置示例
go run ./ui/livemd/demo README.md    # 加载本地文件
```

示例程序仅在内存中修改文档，退出时不写回文件。

| macOS 快捷键 | 功能 |
| --- | --- |
| ⌘1 – ⌘4 | 切换动画时间（120 / 180 / 260 / 380 ms） |
| ⌘5 – ⌘8 | 切换光标宽度和圆角 |
| ⌘0 | 切换输入时的文字淡入和位移动画 |

### 在 Go 项目中使用

为便于合并上游更新，mygolite 沿用模块路径 `github.com/egoist/mygo`。在应用的 `go.mod` 中通过 `replace` 指向本地仓库。以下命令假设仓库位于应用目录的同级目录 `../mygolite`。

```sh
go mod edit -replace=github.com/egoist/mygo=../mygolite
go get github.com/egoist/mygo
```

以下示例创建一个窗口，并将键盘焦点设为编辑器。

```go
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/livemd"
)

func main() {
	doc := livemd.NewDocument("# 你好\n\n这是**实时渲染**的 Markdown。\n")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "示例", Width: 860, Height: 680,
			Content: ui.View(func() {
				livemd.Editor(doc, livemd.Options{FontSize: 16, LineHeight: 1.8, MaxWidth: 640}).
					Style(style.Width(style.Fill), style.Height(style.Fill)).Focus()
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

将代码保存为 `main.go`，执行 `go mod tidy` 和 `go run .`。文件读写由应用负责。

## 性能测试

测试环境为 MacBook Air（M5），屏幕刷新率 60 Hz，使用电池供电。测试文档包含约 100 万个 Unicode 码点。

| 指标 | 测量值（约） |
| --- | ---: |
| 输入事件投递至对应帧显示的平均延迟 | 32 ms |
| 其中，应用处理输入事件的平均耗时 | 2.3 ms |
| 窗口打开耗时 | 92 ms |
| 静置内存占用 | 56 MiB |
| 连续输入时的内存占用 | 133 MB |

短文档静置时的内存占用约为 42 MiB。连续输入时的内存占用由 macOS 的 `footprint` 命令在输入期间读取。

以下工具需要在 macOS 图形会话中运行。

```sh
go run ./internal/inputlatency -mode md-type
go run ./internal/livemdbench
```

[`inputlatency`](internal/inputlatency) 向主线程投递模拟输入事件，以 Metal 报告的帧显示时间为终点。每轮输出平均延迟及 P50、P90、P99，多轮结果取各指标的中位数。

[`livemdbench`](internal/livemdbench) 分别测试空窗口、短文档和长文档，记录窗口打开耗时、内存占用及空闲时的 CPU 使用率、唤醒频率和功耗。

## 与上游的差异

`ui/livemd` 复用了上游 `ui/richtext` 的部分排版、指针事件、键盘和输入法处理代码。本分支已移除 `ui/richtext` 及以下模块。

- Web 界面与 JavaScript 绑定
- 移动端支持与音频模块
- 命令面板、迁移工具和原生库绑定工具
- 除玻璃效果外的插件

## 平台支持

| 平台 | 状态 |
| --- | --- |
| macOS | 主要开发和测试平台 |
| Windows | 已在 Windows 11（x64、Arm64）上测试 |
| Linux | 保留上游实现，已通过编译，暂无维护计划 |

## 测试

```sh
go test ./...
```

需要创建窗口的端到端测试默认跳过。设置环境变量 `MYGO_E2E=1` 可启用这些测试。

## 致谢与许可

本项目基于 [MyGo](https://github.com/egoist/mygo)，保留了上游的提交历史。感谢 MyGo 的作者及贡献者。

项目沿用 [MIT 许可](LICENSE)。`internal/shader` 和 `internal/shaderir` 中源自 Ebitengine 的代码采用 [Apache 2.0 许可](internal/shader/LICENSE)。
