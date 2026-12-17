package main

import (
	"encoding/binary"
	"sort"
	"strings"
	"unicode"
	utf16pkg "unicode/utf16"
)

// Launchpad model (portable): item merge/dedupe, search ranking with
// pinyin-initial matching, .lnk target parsing and grid navigation.
// The Windows side (launchpad_windows.go) supplies the raw items —
// Start Menu .lnk scan, pinned apps, running windows, system entries —
// and paints/launches; everything testable on Linux lives here.

// LaunchSource tags where an item came from; it drives display order,
// dedupe preference and the running/pinned badges.
type LaunchSource int

const (
	SourcePinned LaunchSource = iota
	SourceRunning
	SourceStartMenu
	SourceSystem
)

// System actions (LaunchItem.Action). Kept as plain strings so the
// portable model does not need Win32 constants.
const (
	ActionStartMenu = "start-menu" // simulate the Windows key
	ActionSettings  = "settings"   // ms-settings:
	ActionExplorer  = "explorer"   // File Explorer
	ActionRecycle   = "recycle"    // Recycle Bin
	ActionShutdown  = "shutdown"   // ExitWindowsEx, after confirmation
	ActionRestart   = "restart"    // ExitWindowsEx, after confirmation
	ActionSleep     = "sleep"      // SetSuspendState
)

// LaunchItem is one launchpad tile.
type LaunchItem struct {
	Name string
	// Path is what gets launched (ShellExecuteW): a .lnk, an .exe, or
	// a shell URI such as ms-settings:. Empty for pure system actions.
	Path string
	// TargetPath is the resolved target of a .lnk ("" when unknown);
	// used only for dedupe against pinned/running .exe paths.
	TargetPath string
	// IconPath is where the icon is taken from (usually == Path).
	IconPath string
	// Keywords are extra searchable aliases (English names, synonyms).
	Keywords string
	Source   LaunchSource
	Pinned   bool
	Running  bool
	// Window is the representative running window (HWND as uintptr,
	// 0 when not running). Clicking a running item activates it
	// instead of launching a second copy.
	Window uintptr
	// Action is set for system entries (see Action* constants).
	Action string
}

// SystemLaunchItems are the built-in system entries shown in the
// bottom row and mixed into search results.
func SystemLaunchItems() []LaunchItem {
	return []LaunchItem{
		{Name: "开始菜单", Keywords: "start menu windows 开始", Source: SourceSystem, Action: ActionStartMenu},
		{Name: "设置", Keywords: "settings ms-settings 系统设置", Source: SourceSystem, Action: ActionSettings, Path: "ms-settings:"},
		{Name: "文件资源管理器", Keywords: "explorer file 资源管理器 文件夹 此电脑", Source: SourceSystem, Action: ActionExplorer},
		{Name: "回收站", Keywords: "recycle bin trash 回收", Source: SourceSystem, Action: ActionRecycle},
		{Name: "关机", Keywords: "shutdown power off 关闭计算机", Source: SourceSystem, Action: ActionShutdown},
		{Name: "重启", Keywords: "restart reboot cq 重新启动", Source: SourceSystem, Action: ActionRestart},
		{Name: "睡眠", Keywords: "sleep suspend 休眠 待机", Source: SourceSystem, Action: ActionSleep},
	}
}

// normalizePathKey folds a Windows path for dedupe comparison.
func normalizePathKey(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "/", `\`))
	p = strings.Trim(p, `"`)
	return strings.ToLower(p)
}

// normalizeNameKey folds a display name for dedupe/search: lower-case,
// spaces and common separators removed.
func normalizeNameKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '·' || r == '.' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// MergeLaunchItems merges pinned, running, Start Menu and system items
// (in that priority order) into one deduped list.
//
// Dedupe: two items are the same app when their launch/target paths
// match (a Start Menu .lnk whose target is the pinned/running .exe),
// or — for non-system items — when their normalized names match (the
// user and public Start Menu often both carry the same shortcut).
// Merging keeps the higher-priority item's name/path and ORs the
// pinned/running flags, so a pinned app that is running shows once
// with both badges and still activates its window.
func MergeLaunchItems(groups ...[]LaunchItem) []LaunchItem {
	var out []LaunchItem
	byPath := map[string]int{}
	byName := map[string]int{}
	for _, group := range groups {
		for _, it := range group {
			if strings.TrimSpace(it.Name) == "" && it.Path == "" && it.Action == "" {
				continue
			}
			if it.IconPath == "" {
				it.IconPath = it.Path
			}
			if it.Source == SourcePinned {
				it.Pinned = true
			}
			if it.Source == SourceRunning {
				it.Running = true
			}
			idx := -1
			for _, p := range []string{it.Path, it.TargetPath} {
				if k := normalizePathKey(p); k != "" {
					if i, ok := byPath[k]; ok {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				if k := normalizeNameKey(it.Name); k != "" {
					if i, ok := byName[k]; ok &&
						((out[i].Source != SourceSystem && it.Source != SourceSystem) ||
							(it.Source == SourceSystem && out[i].Source == SourceStartMenu) ||
							(out[i].Source == SourceSystem && it.Source == SourceStartMenu)) {
						// A system entry absorbs a same-named Start
						// Menu shortcut （设置.lnk vs system 设置） so
						// it shows once, in the system row.
						idx = i
					}
				}
			}
			if idx >= 0 {
				mergeInto(&out[idx], it)
				// Register the merged item's other keys too, so a
				// third copy arriving via a different route still
				// finds it.
				registerKeys(byPath, byName, out[idx], idx)
				continue
			}
			idx = len(out)
			out = append(out, it)
			registerKeys(byPath, byName, it, idx)
		}
	}
	return out
}

func registerKeys(byPath, byName map[string]int, it LaunchItem, idx int) {
	for _, p := range []string{it.Path, it.TargetPath} {
		if k := normalizePathKey(p); k != "" {
			if _, ok := byPath[k]; !ok {
				byPath[k] = idx
			}
		}
	}
	if k := normalizeNameKey(it.Name); k != "" {
		if _, ok := byName[k]; !ok {
			byName[k] = idx
		}
	}
}

func mergeInto(dst *LaunchItem, src LaunchItem) {
	dst.Pinned = dst.Pinned || src.Pinned
	dst.Running = dst.Running || src.Running
	if dst.Window == 0 {
		dst.Window = src.Window
	}
	if dst.TargetPath == "" {
		dst.TargetPath = src.TargetPath
	}
	// A pinned/running .exe has no friendly name of its own when the
	// title was just the exe base; the Start Menu name is better.
	if src.Source == SourceStartMenu && dst.Source != SourceStartMenu &&
		looksLikeExeBase(dst.Name) && src.Name != "" {
		dst.Name = src.Name
	}
	if dst.Keywords == "" {
		dst.Keywords = src.Keywords
	}
	if src.Action != "" && dst.Action == "" {
		dst.Action = src.Action
		dst.Source = SourceSystem
		dst.Keywords = src.Keywords
		if src.Path != "" {
			dst.Path = src.Path
		}
	}
}

// looksLikeExeBase reports whether a name is probably a raw exe base
// name (ASCII, no spaces) rather than a friendly app name.
func looksLikeExeBase(name string) bool {
	if name == "" || strings.Contains(name, " ") {
		return false
	}
	for _, r := range name {
		if r > 127 {
			return false
		}
	}
	return true
}

// RunningDisplayName derives an app name from a window title:
// "文档 - Microsoft Word" -> "Microsoft Word", "微信" -> "微信".
// Falls back to the exe base name when the title is empty.
func RunningDisplayName(title, exePath string) string {
	t := strings.TrimSpace(title)
	if t != "" {
		for _, sep := range []string{" - ", " — ", " | "} {
			if i := strings.LastIndex(t, sep); i > 0 {
				if tail := strings.TrimSpace(t[i+len(sep):]); tail != "" {
					return tail
				}
			}
		}
		return t
	}
	return displayName(exePath, "")
}

// IsUninstallShortcut filters the clutter Start Menu folders carry.
func IsUninstallShortcut(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(name, "卸载") ||
		strings.Contains(n, "uninstall") ||
		strings.Contains(n, "unins000")
}

// ---- Search ----

// Search tiers, best first. The required order is
// prefix > pinyin initials > substring > subsequence.
const (
	tierExact = iota
	tierNamePrefix
	tierInitials // exact or prefix match on pinyin initials
	tierSubstring
	tierSubsequence
	tierNone
)

// SearchLaunchItems filters and ranks items for a query. An empty
// query returns items in their merged order (pinned, running, Start
// Menu, system). Matching is case-insensitive and ignores spaces;
// Chinese names match by substring and by pinyin initials
// (微信 -> "wx"), ASCII names also by subsequence ("vsc" -> VS Code
// style). Keywords (English aliases) match at substring tier or
// below, except a keyword prefix which counts as a name prefix.
func SearchLaunchItems(items []LaunchItem, query string) []LaunchItem {
	q := normalizeNameKey(query)
	if q == "" {
		return append([]LaunchItem(nil), items...)
	}
	type scored struct {
		it   LaunchItem
		tier int
		idx  int
	}
	var hits []scored
	for i, it := range items {
		if tier := matchTier(it, q); tier != tierNone {
			hits = append(hits, scored{it, tier, i})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool {
		ha, hb := hits[a], hits[b]
		if ha.tier != hb.tier {
			return ha.tier < hb.tier
		}
		// Within a tier: pinned/running first, then shorter names
		// (closer matches), then original order.
		ra, rb := sourceRank(ha.it), sourceRank(hb.it)
		if ra != rb {
			return ra < rb
		}
		la, lb := len([]rune(ha.it.Name)), len([]rune(hb.it.Name))
		if la != lb {
			return la < lb
		}
		return ha.idx < hb.idx
	})
	out := make([]LaunchItem, len(hits))
	for i, h := range hits {
		out[i] = h.it
	}
	return out
}

func sourceRank(it LaunchItem) int {
	switch {
	case it.Pinned:
		return 0
	case it.Running:
		return 1
	case it.Source == SourceSystem:
		return 2
	default:
		return 3
	}
}

func matchTier(it LaunchItem, q string) int {
	name := normalizeNameKey(it.Name)
	initials := PinyinInitials(it.Name)
	keywords := normalizeNameKey(it.Keywords)
	switch {
	case name == q:
		return tierExact
	case strings.HasPrefix(name, q):
		return tierNamePrefix
	case isASCII(q) && initials != "" && strings.HasPrefix(initials, q):
		return tierInitials
	case strings.Contains(name, q):
		return tierSubstring
	case keywords != "" && strings.Contains(keywords, q):
		return tierSubstring
	case isASCII(q) && initials != "" && strings.Contains(initials, q):
		return tierSubstring
	case isSubsequence(q, name) || isSubsequence(q, initials) ||
		(keywords != "" && isSubsequence(q, keywords)):
		return tierSubsequence
	}
	return tierNone
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return s != ""
}

// isSubsequence reports whether every rune of q appears in s in order.
func isSubsequence(q, s string) bool {
	if q == "" || s == "" {
		return false
	}
	qr := []rune(q)
	i := 0
	for _, r := range s {
		if r == qr[i] {
			i++
			if i == len(qr) {
				return true
			}
		}
	}
	return false
}

// MoveSelection moves a grid selection by (dx, dy) cells, clamped to
// [0, count). Horizontal moves wrap within the row bounds by clamping
// to the list ends; vertical moves keep the column where possible.
func MoveSelection(sel, cols, count, dx, dy int) int {
	if count <= 0 {
		return -1
	}
	if cols < 1 {
		cols = 1
	}
	if sel < 0 {
		sel = 0
	}
	if sel >= count {
		sel = count - 1
	}
	if dx != 0 {
		sel += dx
	}
	if dy != 0 {
		sel += dy * cols
	}
	if sel < 0 {
		sel = 0
	}
	if sel >= count {
		sel = count - 1
	}
	return sel
}

// ---- Pinyin initials ----

// PinyinInitials returns the pinyin first letter of every Han
// character in s plus lower-cased ASCII letters/digits, e.g.
// "微信" -> "wx", "QQ音乐" -> "qqyy", "文件资源管理器" -> "wjzyglq".
// Characters outside the built-in table are skipped.
func PinyinInitials(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		default:
			if c, ok := pinyinInitialTable[r]; ok {
				b.WriteByte(c)
			}
		}
	}
	return b.String()
}

// pinyinInitialTable maps common Han characters to their pinyin first
// letter. It is built from grouped strings (initial + characters) and
// covers everyday vocabulary plus the characters that show up in
// common Chinese app names. Polyphonic characters keep their most
// common reading in app names （长=chang, 乐=yue in 音乐， 行=hang in 银行）.
var pinyinInitialTable = buildPinyinTable()

func buildPinyinTable() map[rune]byte {
	groups := []string{
		"a啊阿锕安按暗案岸",
		"b八巴把爸白百摆败班般搬板办半帮榜包宝保报抱暴爆杯北贝备背被本崩逼鼻比笔必毕闭壁边编变便标表别宾冰兵并病播伯博不布步部吧瓣备忘",
		"c擦才材财采菜参餐残蚕仓藏操草册测层茶查差产长常厂场唱超朝潮车彻沉陈晨称成城乘程吃池迟持尺赤翅冲虫抽仇愁丑出初除楚储触川穿传船窗创吹垂春纯唇词此刺从聪粗促醋催脆翠村存错彩册充",
		"d搭达打大代带待袋单担胆但蛋当挡党刀导岛到道得德的灯登等低底地弟第点电店垫殿雕掉跌蝶顶定订丢东冬懂动冻洞都斗豆读独堵赌杜度渡端短断锻堆队对吨多夺躲钉抖递贷",
		"e额鹅恶饿儿耳二",
		"f发罚法帆翻烦反返犯饭范方防房访放飞非肥费分纷粉奋风封疯峰锋福服浮符幅父付妇负复副富腹份番馈",
		"g该改盖干甘杆赶敢感刚钢港高搞稿告歌格革隔个给根跟更工弓公功攻宫恭共贡勾沟狗购构估古股骨鼓固故顾瓜挂怪关观官馆管灌光广归龟规鬼柜贵国果过稿",
		"h哈海害含寒汉行航毫好号合何和河核盒黑很狠恨横红宏洪候后厚呼乎胡湖虎互户护花华滑画话怀坏欢环还缓换唤患荒黄皇晃灰回会绘惠婚混活火货获惠",
		"j机鸡积基激及吉极即急集几己挤计记纪技际剂季继寄加家嘉假价驾架尖坚间艰监减剪简建健渐江将讲奖交郊浇焦角脚叫教接街节杰洁结截姐解界借今金津紧进近京经惊精景警净竞敬静镜究九酒就救居局橘举巨具剧据聚决绝军均君剪缴寄辑检",
		"k开凯看康抗考靠科壳可渴客课肯空孔控口扣哭苦库裤快宽款狂矿况亏昆困扩夸卡刻",
		"l拉啦来蓝篮懒烂郎狼朗浪劳老雷累类冷离梨礼里理力历立丽利例连联莲脸练链凉梁两亮量辽聊了料列烈猎林临灵铃零领另令刘留流柳六龙楼漏路录陆旅绿虑率略轮论罗逻落哩览鲁录栏拉",
		"m妈马码骂吗买麦卖满慢忙猫毛帽冒没每美妹门们梦迷米秘蜜免面苗描秒妙灭民名明命模摩魔抹末莫默谋某母木目幕慕眠墨",
		"n拿哪那纳奶耐男南难脑闹内能尼你拟逆年念娘鸟尿捏您牛农浓弄奴怒女暖闹",
		"o哦欧偶",
		"p拍排牌派盘判盼旁胖跑泡陪赔配喷盆朋棚鹏批皮疲啤匹片偏篇骗票拼贫频品平评苹屏破迫普谱盘",
		"q七期妻栖欺齐其奇骑棋旗企启起气汽弃器千迁签前钱潜浅欠枪强墙抢桥瞧巧切且亲琴勤青轻倾清情晴请庆穷秋求球区曲取去全权泉拳券缺却确群雀签",
		"r然燃让饶扰绕热人仁认任日荣容融柔肉如入软锐瑞润若弱绒扰",
		"s撒洒赛三伞散桑嗓扫色森杀沙啥山闪陕善商伤上尚烧少绍社设射摄申身深神审肾升生声胜盛剩师诗施十石时识实食史使始士市示世事势试视是室收手守首受售书舒输熟鼠数树竖刷衰帅双水睡顺说硕司私思斯死四寺似饲松送搜苏俗素速宿塑酸算虽随岁碎孙损所索锁锁屏私",
		"t他她它塔台抬太态泰贪摊谈坦探叹汤唐堂糖躺烫逃桃陶讨套特疼腾提题体天田甜填条调跳贴铁厅听庭停通同铜童统痛偷头投透突图涂土吐团推腿退吞托拖脱妥拓腾贴投",
		"w挖娃瓦外弯湾完玩晚万王网往忘望危威微为围维伟尾委未位味畏胃温文闻纹问我沃卧握乌无五午武舞物误雾务忘",
		"x西希息稀溪熙习席袭洗喜戏细下夏先仙鲜闲咸贤衔显险现线限宪陷乡香箱详想响向项像橡消销小晓孝校笑效些协斜鞋写泄谢心新欣信星行形醒兴幸性姓兄熊雄休修秀袖绣须虚需许序续宣玄选学雪血寻巡训讯迅醒销卸",
		"y压牙芽雅亚烟延严言颜眼演验央阳杨洋养样腰邀摇咬药要也业叶页夜一衣医依仪移遗疑已以艺议亦异译易益意因音银引饮印应英迎营影映硬永勇用优忧由邮油游友有又右幼于余鱼渔愉与语玉育预域欲遇元园原圆源远愿院约月乐岳云允运晕映翼",
		"z杂灾栽再在咱暂赞脏葬遭糟早澡造噪则择泽怎增赠扎闸炸摘宅窄债展占站张章涨掌丈仗帐账招找照赵这真针珍诊阵震争征睁蒸整正证政之支知直值职植止只纸指至志制质治致置中忠终钟种重周州洲轴皱昼朱珠猪主住注驻祝著抓专转赚装壮状追准桌子自字宗综总走奏租足族组祖钻嘴最罪醉尊遵昨左作坐座做置",
		// Extra characters common in app names / system UI that the
		// everyday list above may miss. First registration wins, so
		// these only fill gaps.
		"b备忘录便签",
		"d地址订单待办倒计时",
		"h红包还款",
		"j缴费快递寄件",
		"l流水贷款",
		"q优惠券",
		"s收货",
		"y余额",
		"z转账账单",
		"d典滴",
		"x携",
		"h乎",
		"b瓣哔",
		"z资",
		"k酷克", "t淘途涂坛蜓腿庭桃童", "l览萝灵", "w卫蜗", "d档叮咚呆沌",
		"y阅猿耀谊鸦亚育", "m漫么芒咪慕", "z载众纵智", "x象享逊兴箱",
		"q茄驱蜻琪钱切", "a爱", "f樊丰蜂辅", "j晋即居", "g咕瓜",
		"e而", "s谁顺苏盛食闪", "h慧荟盒核", "c橙", "b卜碑",
		"n宁", "p跑配", "k口", "r若荣",
	}
	table := make(map[rune]byte, 2048)
	for _, g := range groups {
		runes := []rune(g)
		if len(runes) < 2 {
			continue
		}
		initial := byte(runes[0])
		for _, r := range runes[1:] {
			if _, ok := table[r]; !ok {
				table[r] = initial
			}
		}
	}
	return table
}

// ---- .lnk target parsing ----

// ParseLnkTarget extracts the local target path from Windows shortcut
// (.lnk) file bytes, or "" when it cannot be determined. It reads the
// LinkInfo structure's LocalBasePath (ANSI or Unicode variant), which
// is enough to dedupe a Start Menu shortcut against the pinned or
// running .exe it points at. Launching still goes through the .lnk
// itself so arguments/working directory are preserved.
func ParseLnkTarget(data []byte) string {
	const headerSize = 76
	if len(data) < headerSize {
		return ""
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 0x4C { // HeaderSize
		return ""
	}
	flags := binary.LittleEndian.Uint32(data[20:24])
	const (
		hasLinkTargetIDList = 0x1
		hasLinkInfo         = 0x2
	)
	off := headerSize
	if flags&hasLinkTargetIDList != 0 {
		if off+2 > len(data) {
			return ""
		}
		idListSize := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2 + idListSize
	}
	if flags&hasLinkInfo == 0 || off+4 > len(data) {
		return ""
	}
	linkInfoSize := int(binary.LittleEndian.Uint32(data[off : off+4]))
	if linkInfoSize < 28 || off+linkInfoSize > len(data) {
		return ""
	}
	info := data[off : off+linkInfoSize]
	infoHeaderSize := int(binary.LittleEndian.Uint32(info[4:8]))
	infoFlags := binary.LittleEndian.Uint32(info[8:12])
	const volumeIDAndLocalBasePath = 0x1
	if infoFlags&volumeIDAndLocalBasePath == 0 {
		return ""
	}
	// Unicode LocalBasePath (present when the header is >= 0x24) is
	// preferred: the ANSI one is in the system code page.
	if infoHeaderSize >= 0x24 && len(info) >= 36 {
		if p := readUTF16Z(info, int(binary.LittleEndian.Uint32(info[28:32]))); p != "" {
			return p
		}
	}
	localBaseOff := int(binary.LittleEndian.Uint32(info[16:20]))
	return readANSIZ(info, localBaseOff)
}

func readANSIZ(b []byte, off int) string {
	if off <= 0 || off >= len(b) {
		return ""
	}
	end := off
	for end < len(b) && b[end] != 0 {
		end++
	}
	if end == off {
		return ""
	}
	return string(b[off:end])
}

func readUTF16Z(b []byte, off int) string {
	if off <= 0 || off+1 >= len(b) {
		return ""
	}
	var units []uint16
	for i := off; i+1 < len(b); i += 2 {
		u := binary.LittleEndian.Uint16(b[i : i+2])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	if len(units) == 0 {
		return ""
	}
	return string(utf16pkg.Decode(units))
}
