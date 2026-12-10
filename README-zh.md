# LiveTV

将Youtube直播作为IPTV电视源

## 安装方法

首先你需要安装Docker，Centos7用家可以直接使用参考这篇教学文档：[How To Install and Use Docker on CentOS 7](https://www.digitalocean.com/community/tutorials/how-to-install-and-use-docker-on-centos-7)

安装好Docker后，只需要使用以下命令即可在本地的9000连接启用LiveTV！

`docker run -d -p9000:9000 juestnow/livetv:latest`

`ghcr.io/qist/livetv:latest`

数据档存储于容器内的`/root/data`目录中，所以建议使用-v指令将这个目录映像到宿主机的目录。

一个使用外部储存目录的例子如下。

`docker run -d --name youtube --restart=always -p9000:9000 -v/mnt/data/livetv:/root/data juestnow/livetv:latest`

` docker run -d --name youtube --restart=always --net=host  -v/opt/data/livetv:/root/data ghcr.io/qist/livetv:latest`



这将在9000连接开启一个使用`/mnt/data/livetv`目录作为存储的LiveTV！容器。

PS:如果不指定外部存储目录，LiveTV！重新启动时将无法读取之前的设定档。

## 使用方法

默认的登入密码是“password”，为了你的安全请及时修改。

首先你要知道如何在外界访问到你的主机，如果你使用VPS或者独立服务器，可以访问`http://你的主机ip:9000`，你应该可以看到以下画面：

![index_page](pic/index-zh.png)

首先你需要在设定区域点击“自动填充”，设定正确的URL。然后点击“储存设定”。

然后就可以添加频道，频道添加成功后就能M3U8档案列的地址进行播放了。

当你使用Kodi之类的播放器，可以考虑使用第一行的M3U档案URL进行播放，会自动生成包含所有频道信息的播放列表。

yt-dlp的文档可以在这里找到=> [https://github.com/yt-dlp/yt-dlp](https://github.com/yt-dlp/yt-dlp)

## 拉取失败排查

如果拉取地址失败，可以按下面顺序尝试（从简单到复杂）：

1. 先在命令后追加运行时与组件参数：

```bash
优先使用:
--js-runtimes node -f b -g {url}
然后尝试使用：
--js-runtimes deno --remote-components ejs:npm -f b -g {url}
```

说明：
- `--js-runtimes node --remote-components ejs:npm` 启用 JS 解析器（部分 YouTube 页面需要）。
- 该参数同样支持点播（VOD）解析。
- deno 解析不可用就使用node解析。
2. 如果还是不可以，再在此基础上追加播放器与 UA：

```bash
--js-runtimes node --remote-components ejs:npm --extractor-args 'youtube:player-client=web' --add-header "User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36" -f b -g {url}
--js-runtimes node --remote-components ejs:npm --extractor-args 'youtube:player-client=android' -f b -g {url}
```

说明：在 Web 表单/配置里填写 `ytdl_args` 时，建议用单引号包住 `--extractor-args` 的值，避免被错误拆分。

## Cookies 获取与配置

当部分频道需要登录才能访问时，可以配置 cookies 让 yt-dlp 正常拉流。

### 如何获取 cookies.txt（Netscape 格式）
1. 使用浏览器登录目标网站（如 YouTube）。
2. 安装浏览器扩展导出 cookies，例如“Get cookies.txt”或“Cookie-Editor”。
3. 使用 Cookie-Editor 时，切换到 YouTube 页面，点击右下角的 Export，复制导出的内容（Netscape 格式）。
4. 将复制内容粘贴到“yt-dlp Cookies 内容”。

### 在 LiveTV 中配置
1. 打开设置页的 “yt-dlp Cookies 内容（可选）”。
2. 将 cookies.txt 的内容粘贴到文本框并保存。
3. 留空并保存即可禁用 cookies。

### 安全说明
- cookies 会保存为数据目录下的 `cookies.txt`，权限为 600。
- 仅支持由页面粘贴内容生成文件，不支持自定义路径或上传文件，避免路径风险。

## 授权与安卓播放器客户端（`player-client=android`）

结论：**yt-dlp 的安卓播放器客户端（`youtube:player-client=android`）不支持 cookies，因此无法使用授权。**“授权”和“安卓客户端”在当前 yt-dlp 中是互斥的。

原因：

- 只有配置了有效登录 cookies（包含 `LOGIN_INFO` 与 `SAPISID` 等）时，yt-dlp 才认为已登录；此时它会直接提示 `Skipping client "android" since it does not support cookies` 并跳过安卓客户端。
- 旧的 OAuth 登录已被移除，会报 `Login with OAuth is no longer supported`。因此 YouTube 目前只有 cookies 这一条授权途径。
- 各客户端对 cookies 的支持情况：
  - 支持：`web`、`web_safari`、`web_embedded`、`web_music`、`web_creator`、`mweb`、`tv`、`tv_downgraded`、`tv_samsung`
  - 不支持：`android`、`android_vr`、`ios`、`visionos`、`tv_simply`

LiveTV 的自动兜底分两种情况：

- **未配置 cookies**：当请求的格式不可用（`Requested format is not available` / `No video formats found`）时，自动改用安卓客户端重试。
- **配置了 cookies**：先改用支持 cookies 的 `mweb` 客户端重试并**保留 cookies**（日志为 `retrying with mweb client (cookies kept: mweb supports them)`）；mweb 能给直播返回 91–96 这类音视频合一的 HLS，`-f b` 可以直接使用，同时保持登录态，不会触发机器人校验。若 mweb 仍失败，再退回安卓客户端并剥离 `--cookies` / `--cookies-from-browser`（日志为 `retrying with android client (cookies dropped: android does not support them)`），作为公开频道的最后兜底。
- 如果在 `ytdl_args` 里自己写了 `--extractor-args 'youtube:player-client=...'`，自动兜底不会触发（不会覆盖你的选择）。

因此，需要登录的频道可以直接依赖 mweb 兜底；若仍报需要授权，通常是 cookies 已失效，重新导出即可。

仍然需要手动指定客户端时：

1. 先在设置页粘贴登录后的 Netscape cookies，保存到 `data/cookies.txt`。
2. 在 `ytdl_args` 中显式指定支持 cookies 的客户端，避免落到安卓兜底，例如：
   ```bash
   --js-runtimes node --remote-components ejs:npm --extractor-args 'youtube:player-client=mweb' -f b -g {url}
   ```
3. 先用命令行确认该频道有可用的单 URL 格式（LiveTV 使用 `-g` + `-f b`，要求输出单个音视频合一的流地址）：
   ```bash
   yt-dlp --cookies /opt/livetv/data/cookies.txt --js-runtimes node \
     --extractor-args 'youtube:player-client=mweb' -F '频道URL'
   ```
   若 mweb 也只返回分离的音视频轨，说明该源无法用单 URL 播放，只能更换客户端/格式或放弃该源。

补充：安卓手机上的 IPTV 播放器只是读取 LiveTV 生成的 M3U/TXT 链接，链接本身没有鉴权，不需要授权；若开启了 TOKEN 功能，把 `?token=...` 一并带上即可。

## 新功能

### 1. 播放列表文件名（基础名）自定义
- 配置项为“基础文件名”，不含扩展名。默认：`lives`
- 实际访问路径按基础名自动派生：
  - M3U: `/{基础名}.m3u`（例如 `/lives.m3u`）
  - TXT: `/{基础名}.txt`（例如 `/lives.txt`）
- 页面提示已更新为“不含扩展名”，修改后立即生效，无需重启

### 2. 频道参数自定义
- 默认值: `c` (例如: `live.m3u8?c=1`)
- 可在配置管理部分自定义

### 3. 分组支持（标准 M3U 组）
- 所有频道带 `group-title`，默认分组为 `youtube`
- “分组”输入框为可输入+下拉提示的 datalist，不预填默认值，点击即可看到全部已有分组
- 后端新增独立 `groups` 表；保存频道时按名称自动创建/关联分组，便于查询与统计
- YouTube 分组可映射到多个标准组名，受配置项 `youtube_m3u_groups` 控制（默认 `YouTube`）。如需调整，可在数据库 `config` 表中修改该键值

### 4. TXT 播放列表
- 首页表格展示 TXT 列表项
- TXT 文件与 M3U 使用同一基础名（见上文“播放列表文件名自定义”）
- TXT 格式：按组输出，每组以 `组名,#genre#` 作为分节头

### 5. 自定义频道 ID
- 支持为频道设置自定义字符串 ID (例如: "news", "sports")
- 每个频道可以有唯一的自定义 ID
- 在频道列表中显示

### 6. 日志输出模式
- 默认: 仅标准输出
- 环境变量 `LIVETV_LOG_FILE=1` 启用文件日志
- 日志存储在 `./data/livetv.log`

### 7. 定时缓存错误处理
- 跟踪失败的频道
- 连续失败 3 次后将频道放入冷却期
- 24 小时冷却期后自动重试

### 8. 自动目录创建
- 如果数据目录不存在则创建
- 确保日志和数据库的正确存储结构

### 9. 版本号
- 启动时显示版本信息
- 当前版本: 2.0.0

### 10. yt-dlp 参数动态生效
- 修改 `ytdl_cmd` / `ytdl_args` / `ytdl_cookies` / `ytdl_timeout` 后无需重启
- 变更会自动清空缓存并立即使用新参数

### 11. 编辑已添加频道
- 在频道列表右侧点击铅笔图标进入编辑模式
- 页面顶部表单会自动填充该频道的“频道名称 / 自定义ID / 分组 / 直播URL / 代理直播数据流”
- 点击“保存修改”提交更新；点击“取消”退出编辑模式并恢复为“添加频道”
- 编辑时若自定义ID留空，会保留原有自定义ID（若原本为空则保持为该频道的数字ID）

### 12. 代理 TS 流式缓存
- 开启代理模式后，TS 分片采用流式缓存机制，边拉取边返回客户端，播放不卡顿
- 多个客户端请求同一个 TS 分片时，共享同一个拉取流，只回源一次
- 缓存采用 LRU 淘汰策略，可配置上限（默认 200MB），超限自动淘汰最久未访问项
- 缓存 TTL 30 秒，后台定时清理过期项
- 配置项 `ts_cache_max_size`：TS 缓存上限（MB），可在设置页面修改
- M3U8 缓存改为存储原始内容，代理/非代理模式共享同一份上游缓存，读取时按需转换

### 13. TOKEN 功能验证（仅本地 Query 校验）
- 用途：给播放列表/拉流接口加一个简单的 Query 校验，避免链接被他人直接拿去用
- 配置项（在配置管理里）：
  - `token_enabled`：默认 `0` 关闭；设为 `1` 开启
  - `token_param`：默认参数名 `token`（可自定义）
  - `token_value`：默认值 `livetv`（可自定义）
- 保护范围：播放列表（`/{基础名}.m3u`、`/{基础名}.txt`）与拉流接口（`/live.m3u8`、`/live.ts`、`/cache.txt`）
- 说明：
  - 只在本服务端校验，不会把 token 转发/透传到上游
  - 开启后，页面生成的 M3U/TXT/频道链接会自动带上 token；M3U8 内部代理 TS 的链接也会自动带上 token
  - 这不是完整鉴权方案；建议配合 HTTPS 使用，并妥善保管 token

示例：
- `http://你的域名:9000/lives.m3u?token=livetv`

nginx 代理设置

```nginx
upstream  youtube {
        least_conn;
        server 127.0.0.1:9000 max_fails=3 fail_timeout=30s;
        keepalive 1000;
}

server {
    listen 80;
    server_name www.xxx.com;
     location / {
        proxy_pass http://youtube;
        proxy_redirect     off;
        proxy_set_header   Host $host;
        proxy_set_header   X-Real-IP    $remote_addr;
        proxy_set_header   X-Forwarded-For  $proxy_add_x_forwarded_for;
        proxy_next_upstream error timeout invalid_header http_502 http_503 http_504;
        proxy_max_temp_file_size 0;
        proxy_connect_timeout      90;
        proxy_send_timeout         90;
        proxy_read_timeout         90;
        proxy_buffer_size          4k;
        proxy_buffers              4 32k;
        proxy_busy_buffers_size    64k;
        proxy_temp_file_write_size 64k;
        proxy_http_version 1.1;
        proxy_set_header Accept-Encoding "";
   }
}
```
