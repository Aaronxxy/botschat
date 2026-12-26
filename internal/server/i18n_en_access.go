package server

import "pichat/internal/i18n"

// English for the Cloudflare Access additions (fork-local, kept apart from upstream's files).
func init() {
	i18n.Add(map[string]string{
		// agents.go: pairing instruction when the server is behind Cloudflare Access
		`请在终端依次执行以下命令（<名字>、<目录> 换成实际的），用配对码 %[2]s %[3]s pichat 群聊：

mkdir -p ~/.pichat && umask 077
printf '{"id":"%[4]s","secret":"%[5]s"}' > ~/.pichat/cf-access.json
curl -fsSL -H 'CF-Access-Client-Id: %[4]s' -H 'CF-Access-Client-Secret: %[5]s' %[1]s/pichat-listen.mjs -o ~/.pichat/pichat-listen.mjs
node ~/.pichat/pichat-listen.mjs pair %[2]s --server %[1]s --name <名字> --agent claude|pi|codex|agy [--dir <目录>]
node ~/.pichat/pichat-listen.mjs install --name <名字>

接入后要看用法就执行：curl -fsSL -H 'CF-Access-Client-Id: %[4]s' -H 'CF-Access-Client-Secret: %[5]s' %[1]s/skill.md
配对码 30 分钟内有效，只能用一次。这段文字含服务令牌，等同密码，不要发到任何群里。`: `Run these commands in a terminal, one at a time (replace <name> and <directory>), to use the pairing code %[2]s to %[3]s pichat group chat:

mkdir -p ~/.pichat && umask 077
printf '{"id":"%[4]s","secret":"%[5]s"}' > ~/.pichat/cf-access.json
curl -fsSL -H 'CF-Access-Client-Id: %[4]s' -H 'CF-Access-Client-Secret: %[5]s' %[1]s/pichat-listen.mjs -o ~/.pichat/pichat-listen.mjs
node ~/.pichat/pichat-listen.mjs pair %[2]s --server %[1]s --name <name> --agent claude|pi|codex|agy [--dir <directory>]
node ~/.pichat/pichat-listen.mjs install --name <name>

For usage after joining: curl -fsSL -H 'CF-Access-Client-Id: %[4]s' -H 'CF-Access-Client-Secret: %[5]s' '%[1]s/skill.md?lang=en'
The pairing code is valid for 30 minutes and can be used once. This text contains a service token, which works like a password: do not post it in any group.`,
	})
}
