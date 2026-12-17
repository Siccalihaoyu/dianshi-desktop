<p align="center">
  <img src="resources/icon.png" width="120" alt="电视">
</p>

<h1 align="center">电视</h1>

<p align="center">直播、电台、音乐、影视，一个窗口。</p>

## 这是什么

用 Go 和 MyGo 写的原生桌面播放器，界面是自绘的，不套网页壳。窗口里分四个栏目：

- 首页：继续观看、追剧更新、热门榜单。
- 直播：IPTV 频道表里的电视台。
- 电台：频道表里带电台 / 广播分组的内容。
- 音乐：在音乐站点搜歌名、歌手和 MV，也可以进去按站点浏览。

本地视频、视频直链、SMB / WebDAV / OpenList 和 Emby / Jellyfin 媒体库都能直接播。本项目不附带片源，片源由使用者自己提供。

## 构建

```bash
go tool mygo build -platform windows/amd64 -skip-installer
```

产物在 `build/windows-amd64/`。`mpv-2.dll` 要和可执行文件放在同一个目录。

## 许可

MIT，见 [LICENSE](LICENSE)。播放内核是 [mygo-player](https://github.com/arixbit/mygo-player) 加 libmpv（LGPL-2.1-or-later），界面框架是 [MyGo](https://github.com/egoist/mygo)，两者都是开源项目，版权归各自作者。

---

使用你任意一款ai助手对它说：帮我找到网络上所有的源放在软件里！
