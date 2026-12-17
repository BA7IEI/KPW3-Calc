# kpw3-calc 🧮📖

> 在菜市场掏出你的 Kindle Paperwhite 3 当计算器，你就是整个菜市场的焦点😆
> 摊主报价三块五，你缓缓举起这块 6 英寸墨水屏，按出 `3.5*2=`，
> 屏幕用一种“我很严肃但在搞笑”的节奏慢慢刷新出 `7`。
> 全场安静三秒——恭喜，你赢了，虽然刚才那笔账你本来心算也行。

![常规界面](preview.png)

## 这玩意儿到底是什么？🤔

一个给**越狱 + KUAL** 的 Kindle Paperwhite 3 用的计算器。它不是网页、不是 App 套壳、
不靠 Python，也不跟你讲什么响应式布局。它就是一段 Go 程序，直接：

- 读写 `/dev/fb0`，自己决定每一帧什么时候刷；
- 独占 `/dev/input/event1`，手指点哪它知道；
- 靠 `lipc` 调前光，顺便把自己伪装成一台正经计算器。

换句话说：Kindle 本来是用来看书的，你偏要拿它算账。很合理。😌

界面坚持纯黑白、空心按钮、整数缩放文字——毕竟墨水屏不是 OLED，
玩渐变和动画只会让它用一种很失望的眼神看着你。

## 它能干点啥？✨

### 按键与表达式 🧮

按键就这些：`0`–`9`、`.`、`+`、`-`、`*`、`/`、`=`、`C`、`<-`，
外加左上角「三」和右上角 `X`。没有科学计算、没有历史记录、没有语音播报——
菜市场不需要这些，抬起手指就是尊严。

主显示区会**实时显示你按下的完整表达式**，从左到右，一位不落：

- 数字、运算符、小数点按输入顺序全部显示，**不截断**；
- 太长就先缩小字号（scale 3 → 2 → 1），再逐字符换行；
- 按 `=` 后，上半部分是完整算式（含 `=`），细线下方是结果；
- 连续运算按从左到右算，别期待它懂先乘除后加减——它很努力，但它是个朴素的计算器。

![长表达式](preview-long.png)

### 结果锁定 🔒

算完了？那就别乱按了。按下 `=`（或者算出 `Error`）之后，界面立刻进入**结果锁定**：

- 数字、小数点、运算符、`=`、`<-` 统统被忽略，算式和结果纹丝不动；
- 唯一解锁键是 `C`：清空一切，从头再来；
- 右上角 `X` 永远是退出通道。

这设计是为了防止你拎着菜、用鼻子误触屏幕，把算好的账毁于一旦。🛒

### 设置菜单 ⚙️

点左上角那个「三」，设置菜单就来了。对，Kindle 上也有汉堡按钮，
它不会给你外卖，但能调亮度。

![设置菜单](preview-menu.png)

| 区域 | 内容 |
| --- | --- |
| `SETTINGS` | 标题；右上角 `X` 关闭，点面板外面也能关 |
| `BRIGHTNESS` | 当前档位 `n/24`，`-` / `+` 逐档调（1..24） |
| `BACKLIGHT` | `ON` / `OFF` 状态一目了然，`TOGGLE` 一键切换 |

- 关背光时亮度写 0，再开自动恢复原来的档位；
- 设置写进数据目录的 `settings.ini`，下次启动自动读取并应用——
  重启之后它还记得你喜欢的亮度，比多数人记得你的咖啡口味靠谱；
- 打开文件是原子的，写坏了就回落到默认档位 12 / 开；
- 设备上用 `lipc-set-prop -i com.lab126.powerd flIntensity <n>` 生效，
  主机模拟器里不调 lipc（它假装自己是 Kindle，但没那么敬业）。

**重要**：开关菜单、调亮度、切背光，都不会动你当前的表达式、结果和锁定状态。
菜单在旁边折腾，算式在原地岁月静好。🍵

### 墨水屏的脾气 ⚡

墨水屏刷新慢、还会留残影，所以本项目对刷新这件事非常抠门：

- 首次上屏以及每 8 次按键，做一次全屏 `gc16` 去残影（`partial` 模式，不黑闪）；
- 普通按键只刷“显示区 + 被点的按钮”的外接矩形，波形 `du`，区域向外对齐到 8px；
- 开关菜单只刷菜单面板矩形，调设置只刷对应那一行——绝不为了改一个数字把整屏叫醒；
- 波形索引从 sysfs 读，更新 ioctl 的多种结构体布局启动时探测；
- 每 700ms 比对一次帧缓冲，被系统偷偷覆盖就默默补画；
- 退出时只还原通过校验的启动快照；校验不过就重启 framework，
  宁可慢几秒，也不给你留一块缺了状态栏的屏幕。

## 目录结构 📁

```
kpw3-calc/
├── README.md              这份相亲自我介绍
├── go.mod                 Go 模块定义（没有外部依赖，很清白）
├── preview*.png           三张预览图，避免你盲盒安装
├── kindle/                往 Kindle 上拷的东西
│   ├── config.xml         KUAL 扩展描述
│   ├── menu.json          KUAL 菜单项
│   ├── launch.sh          启动/停止/诊断脚本
│   └── config.ini.example 可选配置样例
├── dist/                  预编译好的静态 ARM 二进制
│   └── kpw3-calc-arm
└── src/                   Go 源码
    ├── main.go            入口、各种模式与脚本演示
    ├── app.go             事件循环、刷新调度、快照与退出
    ├── calc.go            计算器状态机 + 表达式维护
    ├── calcui.go          布局、按键/菜单、命中测试与绘制
    ├── settings.go        设置状态、持久化、lipc 应用
    ├── textscale.go       整数缩放文字与运算符字形
    ├── *_test.go          离线单元测试
    └── 其余                显示/输入/字体/几何等共用模块
```

## 在 Kindle 上跑起来 🚀

### 部署

把 `kindle/` 下四个文件和 `dist/kpw3-calc-arm` 放进 KUAL 扩展目录，
二进制改名为 `kpw3-calc`：

```sh
DEST=/mnt/us/extensions/kpw3-calc
scp -P <ssh-port> kindle/config.xml kindle/menu.json kindle/launch.sh \
    kindle/config.ini.example <kindle-user>@<kindle-host>:$DEST/
scp -P <ssh-port> dist/kpw3-calc-arm <kindle-user>@<kindle-host>:$DEST/kpw3-calc
ssh -p <ssh-port> <kindle-user>@<kindle-host> \
    "chmod +x $DEST/kpw3-calc $DEST/launch.sh"
```

`config.ini` 可选，不建就全走默认。然后打开 KUAL → 「KPW3 计算器」→「启动计算器」，
或者走命令行：

```sh
ssh -p <ssh-port> <kindle-user>@<kindle-host> "sh $DEST/launch.sh start"
```

`launch.sh start` 会一直等到应用写出 `data/started`（第一帧真的上屏了）才报成功；
20 秒还没上屏就杀掉进程并修屏。毕竟它独占触摸设备，
“进程活着但屏幕没反应”等于一块谁也点不动的板砖——这个坑我们替你踩过了。😅

其它子命令：`stop`、`status`、`demo`、`selftest`、`menudemo`、`probe`、
`touchlog [秒]`、`snapcheck`。

### 从源码构建 🛠️

代码用 build tag 分两套：`device` 是真机（帧缓冲 + evdev + lipc），
`!device` 是主机模拟器（内存屏幕 + 脚本输入 + PNG 输出）。

```sh
cd src
go test ./...

# 设备版：静态 ARM（armv7l / armel）
GOOS=linux GOARCH=arm GOARM=5 CGO_ENABLED=0 \
  go build -trimpath -tags device -ldflags="-s -w" -o ../dist/kpw3-calc-arm .

# 主机模拟器
go build -o /tmp/kpw3-calc-host .
```

需要 Go 1.21+，没有外部依赖。`-trimpath` 让二进制不夹带构建机的本地路径——
发布出去的版本不该泄露你昨天在哪个文件夹里改的代码。🤫

## 怎么验证它没在糊弄你？🧪

```sh
cd src && go test ./...
```

测试覆盖这些正经事：

- 四则运算、连续运算、清除、退格、小数点、除零、重复等号；
- 表达式累积与结果锁定：按 `=` 后各键无效，`C` 才能解锁；
- 表达式渲染：自适应缩放、换行、不截断，运算符与数字居中且有间距；
- UI 几何：按键与菜单命中区不重叠、不越界；
- 设置：持久化读写、档位边界、背光切换、亮度命令参数，菜单操作不改计算器状态。

主机模拟器还能出图，不需要真机：

```sh
/tmp/kpw3-calc-host -mode demo -seedhome -png /tmp/calc.png
/tmp/kpw3-calc-host -mode selftest -png /tmp/calc-selftest.png
/tmp/kpw3-calc-host -mode menudemo -png /tmp/calc-menu.png
# 复现某个表达式的渲染问题
/tmp/kpw3-calc-host -mode selftest -expr '12*3.5=' -result '42' -png /tmp/calc-expr.png
```

## 丑话说在前面 ⚠️

- 只照顾 KPW3 这类 8bpp 灰度、1072×1448 面板和 `cyttsp4_mt` 触摸设备；
  别的固件/分辨率请自己调 `config.ini` 和显示代码。
- 应用独占触摸设备并接管整屏；framework 没跑就拒绝启动，免得你面对一块点不动的屏幕发呆。
- 退出还原依赖启动快照校验；校验失败就重启 framework（慢是慢了点，但干净）。
- 表达式最多 200 个字符；锁定后只能按 `C` 解锁，重复按 `=` 不会二次计算。
- 亮度范围 1..24；背光关会把前光写成 0，摸黑看屏幕会比较励志。🔦
- 主机模拟器不调 lipc，也模拟不了真实手指手感——真机效果还得你自己点一下。
- 预编译二进制用 `-trimpath` 构建，不带构建机本地路径。

## 结语 🎭

它不是最聪明的计算器，但它大概是最适合在菜市场掏出来的那台：
慢半拍的刷新、纯黑白的正经脸、还有按完 `=` 之后谁也别想改结果的倔脾气。

祝你算账愉快，且永远不要在菜市场按错键。😆

## 许可

本地个人项目，随便用、随便改。
