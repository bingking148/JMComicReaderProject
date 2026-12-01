# JMComicReader

2.0 堂堂上线。

在本机搜索、下载和阅读 JM 漫画。站点协议、下载和书架由 Go 引擎完成，界面是 Flutter。Windows 安装包和 Android APK 都自带引擎，不需要另开一台电脑上的服务。

本项目仅供学习交流，请勿用于非法用途。漫画来自网络，程序不会在自有服务器上保存内容。使用前请确认已年满 18 岁。

## 文件放在哪

Windows 安装程序默认把程序装到 `%LOCALAPPDATA%\Programs\JMComicReader`，目录里是 `JMComicReader.exe` 和旁边的 `jmengine.exe`。漫画不在这里。

封面、书架数据库和已下载的漫画在用户数据目录里，更新或重装程序不会清掉：

- Windows：`%APPDATA%\JMComicReader\JMComicReader`
- Android：应用私有目录

Windows 安装向导有两页，互不替代：程序安装位置，以及漫画数据目录。默认数据目录仍是 `%APPDATA%\JMComicReader\JMComicReader`。装好以后可以在桌面版的设置里更改，并选择是否把现有文件搬走。没有选择时，程序不会删除旧目录。卸载安装程序同样不会删除漫画数据。Android 仍使用应用自己的私有目录。

设置页顶部会显示这台机器上的实际路径。漫画文件在其中的 `comics/` 下，一本一个 `{编号}_{标题}` 文件夹。

Linux 和 macOS 可以按下面的步骤自己编译。发布页里没有这两个平台的安装包。

## 使用

- 首页有推荐关键词、分类、每日最新和收藏最多
- 用关键词搜索，或直接输入 JM 编号打开一本。搜索后可以按最新、观看、图片、收藏，以及今日、本周、本月、全部筛选
- 下载可以暂停、继续；已经下完的页会跳过
- 在书架里阅读已下载的漫画，阅读进度按本保存
- 阅读时会按页面和窗口在单页、跨页、长条之间选择，也可以自己指定。可以缩放，也可以用键盘翻页
- 设置里可以改 API 域名、图片域名和同时下载的图片数（1–16），也可以只清理封面缓存

第一次打开需要确认年龄。

## 2.3.0

首页有继续阅读，也可以打开阅读记录，看最近读过的书和停在哪一页。

书架里可以检查已下载的书有没有新章节，只下载缺的页。也可以一次检查整个书架。

搜索和列表可以多选，放进下载队列。队列可以调顺序、暂停、继续或取消。手机上可以只在 Wi-Fi 或以太网下载。

书架可以打本地标签，也可以自己建分类，再按标签或分类筛选。

设置里可以检查这个仓库的 GitHub 发布页有没有更新，并经更新代理下载安装包。更新代理单独填写：留空就是本机 `127.0.0.1:7897`，输入框里用灰色占位提示这个默认值；填了 `127.0.0.1:10090` 或 `http://127.0.0.1:10090` 就用填写的地址。它不改变漫画用的 HTTP 代理，那个留空仍然是直连。随机一本从本机书架抽；读过的书会按标签给出本机上的相近推荐。阅读统计是单独一页。

同一局域网里可以发送或接收书架，包括进度、标签和阅读记录。需要配对码，大约十分钟后自己停，只接受局域网地址。

Android 阅读时音量键可以翻页。屏幕常亮只在打开漫画时生效，离开阅读会关掉。

打上 `v2.3.0` 标签后，发布页会放这两个文件：`JMComicReader-2.3.0-arm64.apk` 和 `JMComicReader-Setup-v2.3.0.exe`。

2.2.0 的 Android 安装包是用调试密钥签的。2.3.0 起改用一把固定的发布密钥。已经装了 2.2.0 的手机，如果新包装出来的签名和旧包不同，需要先卸载一次才能装上。从 2.3.0 往后，同一把密钥可以覆盖安装，漫画数据在应用私有目录里，卸载会清掉，卸之前先在局域网里同步到另一台设备，或自行备份。

## 2.2.0

Windows 安装向导可以分别选择程序目录和漫画数据目录。设置里可以更改数据目录、打开漫画目录、导入文件夹或 zip / cbz、查看占用、只清理封面缓存，以及重新扫描书架。关于页有版本和仓库链接。

首页有推荐关键词、分类、每日最新和收藏最多。搜索后可以按排序和时间筛选。

取消下载会先确认。确认后删除这次已下载的文件；点「留下」则继续。暂停保留已下的页。

会记住较快的官方线路，列表和封面可以先用缓存。设置里的 HTTP 或 HTTPS 代理默认关闭。

- [v2.2.0](https://github.com/bingking148/JMComicReaderProject/releases/tag/v2.2.0)
- [Android arm64 APK](https://github.com/bingking148/JMComicReaderProject/releases/download/v2.2.0/JMComicReader-2.2.0-arm64.apk)
- [Windows 安装程序](https://github.com/bingking148/JMComicReaderProject/releases/download/v2.2.0/JMComicReader-Setup-v2.2.0.exe)

## 2.1.0

阅读器打开后直接看页面。点页面中间或按 Esc 才显示工具条。底栏是上一话、页码滑块和下一话。适宽、底色、遮光、方向和长条滚动在阅读设置里。目录和页面缩略图可以跳转。

- [v2.1.0](https://github.com/bingking148/JMComicReaderProject/releases/tag/v2.1.0)
- [Android arm64 APK](https://github.com/bingking148/JMComicReaderProject/releases/download/v2.1.0/JMComicReader-2.1.0-arm64.apk)
- [Windows 安装程序](https://github.com/bingking148/JMComicReaderProject/releases/download/v2.1.0/JMComicReader-Setup-v2.1.0.exe)

## 从 1.x 搬过来

2.0 不读取旧的 `comics.db`，也不再生成 PDF。

如果旧下载是 `{编号}_{标题}/`，里面是章节子目录，或者图片直接铺在这一层，把这些文件夹拷进上面的 `comics/`，然后在设置里点「重新扫描书架」。也可以在设置里导入这样的文件夹，或同样结构的 zip / cbz。已经下完的书不会被导入覆盖。

`jm_option.yml` 不会导入。域名和下载并发在设置页里改。

1.x 的 Python 程序还在 [`legacy/`](legacy/)，可以照旧运行：

```bash
cd legacy
pip install -r requirements.txt
python start.py
```

`python desktop_app.py` 也行。

## 从源码构建

需要 Go 1.22 或更新版本，以及 Flutter 3.27 或更新版本。打 v2.3.0 用的是 Go 1.22.12 和 Flutter 3.47.9。编 Android 还需要 Android SDK 和 NDK。

```bash
scripts/build-engine.sh

cd app
flutter pub get
flutter test
flutter run -d linux
```

把 `linux` 换成 `windows` 或 `macos` 即可。工作目录在 `app/` 时，程序会找 `app/bin/jmengine`（Windows 是 `jmengine.exe`）。也可以用环境变量 `JM_ENGINE` 指向这个文件。

Windows 安装包在打 `v2.3.0` 标签时由 GitHub Actions 生成。本地可以这样编：

```bat
cd engine
set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w" -o ../app/bin/jmengine.exe ./cmd/jmengine
cd ../app
flutter build windows
ISCC /DAppVersion=2.3.0 app\windows\installer\JMComicReader.iss
```

Linux：

```bash
scripts/build-engine.sh
cd app && flutter build linux
```

产物在 `app/build/linux/x64/release/bundle/`。

Android 只编了 arm64：

```bash
scripts/build-android-engine.sh
cd app && flutter build apk --release --target-platform android-arm64
```

`scripts/build-android-engine.sh` 会把 gomobile 固定在仍能用 Go 1.22 编译的那个修订上。

仓库里的发布流程用四条 GitHub Actions 机密签 Android 安装包，密钥文件本身不进仓库：

- `ANDROID_KEYSTORE_BASE64`：`keytool` 生成的 `.jks`，整份做 base64
- `ANDROID_KEYSTORE_PASSWORD`：库密码
- `ANDROID_KEY_ALIAS`：密钥别名
- `ANDROID_KEY_PASSWORD`：密钥密码

在一台自己的电脑上做一次，然后把输出填进仓库的 Settings → Secrets and variables → Actions。不要把 `.jks` 或密码提交上来。

```bash
keytool -genkeypair -v -keystore jmcomic-release.jks -alias jmcomic -keyalg RSA -keysize 2048 -validity 10000
base64 -w 0 jmcomic-release.jks
```

Windows 上如果没有 `base64 -w 0`，可以用 `certutil -encode` 再去掉头尾，或在 WSL 里执行上面的 `base64`。别名不一定要叫 `jmcomic`，和 `ANDROID_KEY_ALIAS` 一致即可。本地没有这四项时，`flutter build apk --release` 仍用调试签名，方便自己跑。GitHub 上的发布任务缺任何一项都会停下来，不会再把调试签名的包装进发布页。

macOS 先把引擎编到 `app/bin/jmengine`，再执行 `flutter build macos`。iOS 工程在仓库里，但没有打过包。

只启动引擎、不打开界面：

```bash
cd engine && go run ./cmd/jmengine -data /tmp/jmcomic
```

正常时会打印一行 `READY`，后面是端口和令牌。

测试不访问外网：

```bash
cd engine && go test ./...
cd app && flutter test
```

## 目录

- [`engine/`](engine/)：Go 引擎。`cmd/jmengine` 是桌面进程，`jmengine/` 是嵌进 Android 的入口
- [`app/`](app/)：Flutter 界面和阅读器
- [`legacy/`](legacy/)：1.x 的 Python 程序
- [`scripts/`](scripts/)：编译引擎的脚本

## 许可

[MIT](LICENSE)。代码仓库：<https://github.com/bingking148/JMComicReaderProject>
