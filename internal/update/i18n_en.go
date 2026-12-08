package update

import "pichat/internal/i18n"

// English versions of update errors and status shown on the admin page, keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		"正在更新，请稍候":                                  "An update is in progress, please wait",
		"已用 PICHAT_UPDATE=off 关闭在线更新":               "Online updates are turned off with PICHAT_UPDATE=off",
		"在线更新只支持 Linux 和 macOS（当前 %s）":              "Online updates only support Linux and macOS (this is %s)",
		"PICHAT_UPDATE_REPO 格式不对（应为 owner/name）：%s": "PICHAT_UPDATE_REPO is malformed (should be owner/name): %s",
		"%s 返回 %s":                     "%s returned %s",
		"%s 还没有发布版本":                   "%s has no releases yet",
		"解析 GitHub 响应失败：%v":            "Could not parse the GitHub response: %v",
		"发布的标签 %q 不是 vX.Y.Z":           "The release tag %q is not vX.Y.Z",
		"最新版本 %s 没有 %s 的程序":            "The latest release %s has no program for %s",
		"版本号格式不对：%q":                   "Invalid version: %q",
		"当前已经是 %s，不需要更新到 %s":           "Already running %s, no need to update to %s",
		"读取发布信息失败：%v":                  "Could not read the release: %v",
		"%s 没有 %s/%s 的程序（%s）":          "%s has no program for %s/%s (%s)",
		"程序太大（%d 字节）":                  "The program is too large (%d bytes)",
		"下载失败：%v":                      "Download failed: %v",
		"下载内容超过 200 MB":                "The download is larger than 200 MB",
		"校验失败：下载内容的 sha256 是 %s，应为 %s": "Verification failed: the download's sha256 is %s, expected %s",
		"无法校验下载内容":                     "cannot verify the download",
		"无法校验下载内容：读取 SHA256SUMS 失败：%v": "cannot verify the download: could not read SHA256SUMS: %v",
		"无法校验下载内容：SHA256SUMS 里没有 %s":   "cannot verify the download: %s is not in SHA256SUMS",
		"数据目录不允许执行程序（noexec），请用重新构建镜像/替换程序的方式更新": "the data directory does not allow executing programs (noexec); update by rebuilding the image / replacing the program",
		"新版本无法在本机运行：10 秒内没有响应":                   "the new version cannot run on this machine: no response within 10 seconds",
		"新版本无法在本机运行：%v":                          "the new version cannot run on this machine: %v",
		"新版本无法在本机运行：version 输出 %q，应为 %s":         "the new version cannot run on this machine: version printed %q, expected %s",
		"当前运行的就是内置版本":                            "The built-in version is already running",
		"找不到内置程序 %s":                             "Cannot find the built-in program %s",
	})
}
