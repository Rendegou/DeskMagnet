package search

import "strings"

type aliasRule struct {
	triggers []string
	aliases  []string
}

// steamAppAliases maps well-known Steam AppIDs (steam://rungameid/<id>) to
// common Chinese & English names so English-only Steam .url shortcuts are instantly
// discoverable via Chinese queries and Pinyin (e.g. "以撒" / "yisa" / "ys" -> Binding of Isaac).
var steamAppAliases = map[string][]string{
	"250900":  {"以撒的结合", "以撒", "以撒重生", "以撒忏悔", "isaac"},
	"1145360": {"哈迪斯", "黑帝斯", "冥界"},
	"1145350": {"哈迪斯2", "黑帝斯2"},
	"646570":  {"杀戮尖塔", "尖塔", "爬塔"},
	"578080":  {"绝地求生", "吃鸡", "pubg"},
	"730":     {"反恐精英", "cs2", "csgo"},
	"570":     {"刀塔", "dota2"},
	"367520":  {"空洞骑士"},
	"1245620": {"艾尔登法环", "老头环", "法环"},
	"1091500": {"赛博朋克", "2077"},
	"2358720": {"黑神话悟空", "黑神话", "悟空"},
	"2379780": {"小丑牌", "巴拉特罗"},
	"413150":  {"星露谷物语", "星露谷"},
	"105600":  {"泰拉瑞亚"},
	"1172470": {"派派", "apex英雄"},
	"588650":  {"死亡细胞", "重生细胞"},
	"504230":  {"蔚蓝"},
	"814380":  {"只狼"},
	"292030":  {"巫师3", "巫师", "昆特牌"},
	"1174180": {"荒野大镖客", "大表哥"},
	"271590":  {"侠盗猎车手", "gta5", "给他爱"},
	"1623730": {"幻兽帕鲁", "帕鲁"},
	"582010":  {"怪物猎人世界", "怪猎"},
	"1446780": {"怪物猎人崛起", "怪猎"},
	"2246340": {"怪物猎人荒野", "怪猎"},
	"294100":  {"环世界", "边缘世界"},
	"427520":  {"异星工厂"},
	"289070":  {"文明6", "文明"},
	"1086940": {"博德之门", "博德之门3"},
	"322330":  {"饥荒", "饥荒联机版"},
	"632360":  {"雨中冒险", "雨中冒险2"},
	"892970":  {"英灵神殿"},
	"1966720": {"致命公司"},
	"252490":  {"腐蚀"},
	"381210":  {"黎明杀机"},
	"553850":  {"绝地潜兵", "地狱潜者"},
	"251570":  {"七日杀"},
	"1938090": {"使命召唤", "cod"},
	"1426210": {"双人成行"},
	"2001120": {"双影奇境"},
	"1817070": {"漫威蜘蛛侠", "蜘蛛侠"},
	"1593500": {"战神"},
	"124562":  {"黑暗之魂", "黑魂"},
	"374320":  {"黑暗之魂3", "黑魂3"},
	"1794680": {"吸血鬼幸存者"},
	"1942280": {"土豆兄弟"},
	"1142710": {"全面战争战锤", "战锤"},
	"1222670": {"模拟人生"},
	"255710":  {"城市天际线", "天际线"},
	"261550":  {"骑马与砍杀", "骑砍"},
	"394360":  {"钢铁雄心"},
	"236850":  {"欧陆风云"},
	"281990":  {"群星"},
	"4000":    {"盖瑞模组", "gmod"},
	"440":     {"军团要塞"},
	"550":     {"求生之路"},
	"620":     {"传送门"},
	"1085660": {"命运2"},
	"230410":  {"星际战甲", "仓鼠"},
	"275850":  {"无人深空"},
	"264710":  {"深海迷航"},
	"304930":  {"未转变者"},
	"739630":  {"恐鬼症"},
	"1097150": {"糖豆人"},
	"945360":  {"太空狼人杀"},
	"1263850": {"足球经理"},
	"1551360": {"极限竞速地平线", "地平线5"},
	"1237970": {"泰坦陨落"},
}

// keywordAliasRules enriches English or abbreviated desktop apps/games with
// natural Chinese/English aliases and category synonyms.
var keywordAliasRules = []aliasRule{
	// Games & platforms
	{triggers: []string{"binding of isaac", "isaac-ng", "isaac"}, aliases: []string{"以撒的结合", "以撒", "以撒重生", "以撒忏悔"}},
	{triggers: []string{"hades"}, aliases: []string{"哈迪斯", "黑帝斯"}},
	{triggers: []string{"slay the spire"}, aliases: []string{"杀戮尖塔", "尖塔", "爬塔"}},
	{triggers: []string{"pubg", "battlegrounds"}, aliases: []string{"绝地求生", "吃鸡"}},
	{triggers: []string{"hollow knight"}, aliases: []string{"空洞骑士"}},
	{triggers: []string{"elden ring"}, aliases: []string{"艾尔登法环", "老头环", "法环"}},
	{triggers: []string{"cyberpunk"}, aliases: []string{"赛博朋克", "2077"}},
	{triggers: []string{"black myth", "wukong"}, aliases: []string{"黑神话悟空", "黑神话", "悟空"}},
	{triggers: []string{"balatro"}, aliases: []string{"小丑牌", "巴拉特罗"}},
	{triggers: []string{"stardew"}, aliases: []string{"星露谷物语", "星露谷"}},
	{triggers: []string{"terraria"}, aliases: []string{"泰拉瑞亚"}},
	{triggers: []string{"minecraft"}, aliases: []string{"我的世界", "mc"}},
	{triggers: []string{"valorant"}, aliases: []string{"无畏契约", "瓦罗兰特"}},
	{triggers: []string{"league of legends"}, aliases: []string{"英雄联盟", "联盟", "lol"}},
	{triggers: []string{"genshin", "yuanshen"}, aliases: []string{"原神"}},
	{triggers: []string{"star rail", "starrail"}, aliases: []string{"崩坏星穹铁道", "星铁", "崩铁"}},
	{triggers: []string{"zenless"}, aliases: []string{"绝区零"}},
	{triggers: []string{"overwatch"}, aliases: []string{"守望先锋", "ow"}},
	{triggers: []string{"counter-strike", "cs2", "csgo"}, aliases: []string{"反恐精英"}},
	{triggers: []string{"dota"}, aliases: []string{"刀塔"}},
	{triggers: []string{"apex"}, aliases: []string{"派派", "apex英雄"}},
	{triggers: []string{"dead cells"}, aliases: []string{"死亡细胞", "重生细胞"}},
	{triggers: []string{"sekiro"}, aliases: []string{"只狼"}},
	{triggers: []string{"witcher"}, aliases: []string{"巫师"}},
	{triggers: []string{"red dead"}, aliases: []string{"荒野大镖客", "大表哥"}},
	{triggers: []string{"palworld"}, aliases: []string{"幻兽帕鲁", "帕鲁"}},
	{triggers: []string{"monster hunter"}, aliases: []string{"怪物猎人", "怪猎"}},
	{triggers: []string{"trails in the sky", "空之轨迹"}, aliases: []string{"空之轨迹", "轨迹", "trails"}},
	{triggers: []string{"steam"}, aliases: []string{"蒸汽", "游戏平台"}},
	{triggers: []string{"epic games"}, aliases: []string{"e宝", "虚幻"}},
	{triggers: []string{"ubisoft"}, aliases: []string{"育碧"}},
	{triggers: []string{"ea app", "eadesktop", "electronic arts"}, aliases: []string{"艺电", "橘子"}},
	{triggers: []string{"battle.net", "battlenet"}, aliases: []string{"战网", "暴雪"}},
	{triggers: []string{"wegame"}, aliases: []string{"腾讯游戏"}},
	{triggers: []string{"完美世界竞技平台"}, aliases: []string{"完美", "cs2", "pwa"}},

	// Dev & AI tools
	{triggers: []string{"visual studio code", "vscode"}, aliases: []string{"vscode", "vsc", "代码编辑器", "编辑器"}},
	{triggers: []string{"visual studio"}, aliases: []string{"vs", "微软开发"}},
	{triggers: []string{"intellij", "idea"}, aliases: []string{"java", "开发"}},
	{triggers: []string{"goland"}, aliases: []string{"golang", "go"}},
	{triggers: []string{"pycharm"}, aliases: []string{"python"}},
	{triggers: []string{"webstorm"}, aliases: []string{"前端", "javascript", "typescript"}},
	{triggers: []string{"datagrip", "navicat", "dbeaver", "dbx"}, aliases: []string{"数据库", "sql"}},
	{triggers: []string{"another redis", "redis"}, aliases: []string{"缓存", "数据库"}},
	{triggers: []string{"cursor"}, aliases: []string{"ai编辑器", "代码"}},
	{triggers: []string{"antigravity"}, aliases: []string{"反重力", "agy", "ai"}},
	{triggers: []string{"claude"}, aliases: []string{"克劳德", "ai"}},
	{triggers: []string{"deepseek"}, aliases: []string{"深度求索", "ai"}},
	{triggers: []string{"kimi"}, aliases: []string{"月之暗面", "ai"}},
	{triggers: []string{"blender"}, aliases: []string{"建模", "3d", "渲染"}},
	{triggers: []string{"unity"}, aliases: []string{"游戏引擎", "引擎"}},
	{triggers: []string{"docker"}, aliases: []string{"容器"}},
	{triggers: []string{"postman", "apifox"}, aliases: []string{"接口", "api"}},
	{triggers: []string{"tabby", "terminal", "xshell", "finalshell", "mobaxterm"}, aliases: []string{"终端", "命令行", "ssh"}},
	{triggers: []string{"vmware", "virtualbox"}, aliases: []string{"虚拟机"}},
	{triggers: []string{"wireshark"}, aliases: []string{"抓包", "网络分析"}},
	{triggers: []string{"git", "github"}, aliases: []string{"版本控制", "代码托管"}},

	// Browsers, daily, communication, media, utilities
	{triggers: []string{"chrome"}, aliases: []string{"谷歌浏览器", "谷歌", "浏览器"}},
	{triggers: []string{"msedge", "microsoft edge"}, aliases: []string{"微软浏览器", "浏览器", "edge"}},
	{triggers: []string{"firefox"}, aliases: []string{"火狐", "浏览器"}},
	{triggers: []string{"wechat", "微信"}, aliases: []string{"微信", "wechat", "wx"}},
	{triggers: []string{"feishu", "lark", "飞书"}, aliases: []string{"飞书", "lark", "feishu"}},
	{triggers: []string{"telegram"}, aliases: []string{"电报", "纸飞机", "tg"}},
	{triggers: []string{"discord"}, aliases: []string{"语音", "社区", "dc"}},
	{triggers: []string{"notion"}, aliases: []string{"笔记", "文档"}},
	{triggers: []string{"obsidian"}, aliases: []string{"黑曜石", "笔记", "markdown"}},
	{triggers: []string{"everything"}, aliases: []string{"全局搜索", "文件搜索", "搜索"}},
	{triggers: []string{"clash", "flclash", "v2ray", "mihomo"}, aliases: []string{"代理", "梯子", "科学上网"}},
	{triggers: []string{"obs"}, aliases: []string{"录屏", "直播", "推流"}},
	{triggers: []string{"focusee"}, aliases: []string{"录屏", "屏幕录制"}},
	{triggers: []string{"potplayer", "vlc", "mpv"}, aliases: []string{"播放器", "视频"}},
	{triggers: []string{"spotify", "netease", "网易云"}, aliases: []string{"音乐", "听歌"}},
	{triggers: []string{"snipaste", "pixpin"}, aliases: []string{"截图", "贴图"}},
	{triggers: []string{"wise disk", "dism++"}, aliases: []string{"清理", "磁盘清理", "垃圾清理"}},
	{triggers: []string{"7-zip", "winrar", "bandizip"}, aliases: []string{"压缩", "解压"}},
	{triggers: []string{"aliyunpan", "阿里云盘"}, aliases: []string{"阿里云盘", "网盘"}},
	{triggers: []string{"baidunetdisk", "百度网盘"}, aliases: []string{"百度网盘", "网盘"}},
	{triggers: []string{"photoshop"}, aliases: []string{"ps", "修图", "图片编辑"}},
	{triggers: []string{"premiere"}, aliases: []string{"pr", "剪辑", "视频剪辑"}},
	{triggers: []string{"watt toolkit", "steam++"}, aliases: []string{"瓦特工具箱", "加速"}},
	{triggers: []string{"boss直聘"}, aliases: []string{"招聘", "求职", "找工作"}},
	{triggers: []string{"hp support"}, aliases: []string{"惠普", "驱动"}},
	{triggers: []string{"nvidia"}, aliases: []string{"英伟达", "显卡"}},
}

// resolveAliases gathers curated bilingual aliases for a desktop item based on its
// Steam AppID, display name, target path, and shortcut description.
func resolveAliases(nameLower, targetLower, descLower string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(list []string) {
		for _, a := range list {
			la := strings.ToLower(strings.TrimSpace(a))
			if la == "" || la == nameLower || seen[la] {
				continue
			}
			seen[la] = true
			out = append(out, la)
		}
	}

	if appID := extractSteamAppID(targetLower); appID != "" {
		if list, ok := steamAppAliases[appID]; ok {
			add(list)
		}
	}

	hay := nameLower
	if targetLower != "" {
		hay += " " + targetLower
	}
	if descLower != "" {
		hay += " " + descLower
	}

	for _, rule := range keywordAliasRules {
		for _, trig := range rule.triggers {
			if strings.Contains(hay, trig) {
				add(rule.aliases)
				break
			}
		}
	}
	return out
}

func extractSteamAppID(targetLower string) string {
	const prefix = "steam://rungameid/"
	idx := strings.Index(targetLower, prefix)
	if idx < 0 {
		return ""
	}
	rest := targetLower[idx+len(prefix):]
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	return rest[:end]
}
