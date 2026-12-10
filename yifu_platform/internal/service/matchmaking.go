package service

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
)

// shortcut: 单进程内存匹配队列 + 状态轮询，多实例横向扩服时升级为 Redis 队列 + 推送通知。

type mmUnit struct {
	unitID      string
	mode        string
	formationID string
	playerIDs   []string
	enqueuedAt  time.Time
}

const matchGrantTTL = 10 * time.Minute

type mmMatchedGrant struct {
	mode         string
	roomID       string
	matchID      string
	battleTicket string
	battleWsUrl  string
	matchedAt    time.Time
}

var forgeTierNames = [6]string{"未炼", "凡", "灵", "宝", "仙", "鸿蒙"}
var forgeSuccessPct = [5]int{100, 85, 70, 55, 40} // 0->1..4->5，100% 不掉级，满 3 次失败保底必成

func ensureForgeTiers(p *domain.PlayerProfile) []int {
	if len(p.ForgeTiers) == 4 {
		return p.ForgeTiers
	}
	out := make([]int, 4)
	copy(out, p.ForgeTiers)
	p.ForgeTiers = out
	return out
}

func sumForgeTiers(p *domain.PlayerProfile) int {
	if p == nil {
		return 0
	}
	total := 0
	for _, t := range p.ForgeTiers {
		if t > 0 {
			total += minInt(5, t)
		}
	}
	return minInt(20, total)
}

func randInt100() int {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(binary.BigEndian.Uint32(b[:]) % 100)
}

// GetCurrentRotation 按 UTC+8 周一 05:00 零时钟确定性轮换：5 周五行词缀 + 3 大零加肝娱乐模式。
func (s *PlatformService) GetCurrentRotation(now time.Time) domain.RotationInfoResponse {
	const mondayFiveAmUtc8Offset = int64(3*86400 + 21*3600)
	sec := now.UTC().Unix() - mondayFiveAmUtc8Offset
	week := int(sec / (7 * 86400))
	if week < 0 {
		week = 0
	}
	wuxing := []struct{ id, title, desc string }{
		{"wuxing_jin", "金·锋芒破阵周", "全员符法伤害 +15%，首领气血 +15%（共享常规奖励池，不加肝）"},
		{"wuxing_mu", "木·灵脉涤尘周", "全员每 3 秒回血 +3，首领周期小幅回血（共享常规奖励池）"},
		{"wuxing_shui", "水·蓄势聚灵周", "全员法宝冷却 -15%，阵域范围 +0.25（共享常规奖励池）"},
		{"wuxing_huo", "火·烈焰连携周", "火符与天雷伤害 +25%，首领提早现身（共享常规奖励池）"},
		{"wuxing_tu", "土·守御反震周", "全员最大气血 +25，近身反震 +10（共享常规奖励池）"},
	}
	modes := []struct{ id, title, desc string }{
		{"skill_clone", "万法同源 · 法宝克隆赛", "全员锁定同 1 把本命法宝爽刷，100% 公平拉平、零养成门槛"},
		{"guard_furnace", "护卫招财炉", "1~5 人守护广场中央聚宝炉 3 分钟，拾取元宝自动修炉回血"},
		{"polarity_doufa", "阴阳易势斗法", "2v2~5v5 斗法每 25 秒切换阳/阴极 +40% 爆发，100% 公平拉平"},
	}
	cloneWeapons := []struct{ id, title string }{
		{"weapon_sword", "飞剑诀"},
		{"weapon_thunder", "掌心雷"},
		{"weapon_shuriken", "八卦旋镖"},
		{"weapon_molotov", "三昧火符"},
		{"weapon_dagger", "寒芒飞刀"},
	}
	w := wuxing[week%len(wuxing)]
	m := modes[week%len(modes)]
	cw := cloneWeapons[week%len(cloneWeapons)]
	return domain.RotationInfoResponse{
		Ok:                true,
		WeekIndex:         week,
		WeeklyAffixID:     w.id,
		WeeklyAffixTitle:  w.title,
		WeeklyAffixDesc:   w.desc,
		FeaturedMode:      m.id,
		FeaturedModeTitle: m.title,
		FeaturedModeDesc:  m.desc,
		CloneWeaponID:     cw.id,
		CloneWeaponTitle:  cw.title,
	}
}

// EnhanceForge 大厅免费 PvE 炼器台：只消耗对局免费产出的灵粹（严禁人民币/灵币直购），100% 不掉级 + 3 败硬保底。
func (s *PlatformService) EnhanceForge(req domain.ForgeEnhanceRequest) (domain.ForgeEnhanceResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.ForgeEnhanceResponse{}, errors.New("player not found")
	}
	if req.SlotIndex < 0 || req.SlotIndex >= 4 {
		return domain.ForgeEnhanceResponse{}, errors.New("slotIndex must be 0..3")
	}
	tiers := ensureForgeTiers(p)
	cur := tiers[req.SlotIndex]
	if cur >= 5 {
		return domain.ForgeEnhanceResponse{}, errors.New("slot already at max tier (鸿蒙)")
	}
	cost := 30 + cur*20
	if p.ForgeEssence < cost {
		return domain.ForgeEnhanceResponse{}, fmt.Errorf("insufficient free forge essence: need %d, have %d", cost, p.ForgeEssence)
	}
	p.ForgeEssence -= cost
	pityTriggered := p.ForgePity >= 3
	succeeded := pityTriggered || randInt100() < forgeSuccessPct[cur]
	if succeeded {
		tiers[req.SlotIndex] = cur + 1
		p.ForgePity = 0
	} else {
		p.ForgePity++
	}
	s.incEventLocked("pve_forge_enhance")
	s.persistLocked()
	newTier := tiers[req.SlotIndex]
	return domain.ForgeEnhanceResponse{
		Ok:            true,
		SlotIndex:     req.SlotIndex,
		Succeeded:     succeeded,
		PityTriggered: pityTriggered,
		NewTier:       newTier,
		NewTierName:   forgeTierNames[newTier],
		ForgePity:     p.ForgePity,
		EssenceSpent:  cost,
		EssenceLeft:   p.ForgeEssence,
		PveOnlyNotice: "免费灵粹炼器永不掉级且仅 PvE 生效；1v1/斗法/克隆赛自动拉平。",
		Profile:       cloneProfile(p),
	}, nil
}

func isMatchmakableMode(mode string) bool {
	switch mode {
	case "coop", "duel_1v1", "doufa", "skill_clone", "guard_furnace", "polarity_doufa":
		return true
	default:
		return false
	}
}

func targetMatchPlayers(mode string) int {
	switch mode {
	case "duel_1v1":
		return 2
	case "doufa", "polarity_doufa":
		return 10
	default:
		return 5
	}
}

func isDoufaQueueMode(mode string) bool {
	return mode == "doufa" || mode == "polarity_doufa"
}

// EnqueueMatchmaking 加入一键快速匹配（散人与 2~5 人小队作为不可拆单位混排，支持动态扩窗不卡死）。
func (s *PlatformService) EnqueueMatchmaking(req domain.MatchmakingEnqueueRequest) (domain.MatchmakingStatusResponse, error) {
	mode := req.Mode
	if mode == "" {
		mode = "coop"
	}
	if !isMatchmakableMode(mode) {
		return domain.MatchmakingStatusResponse{}, errors.New("unsupported matchmaking mode")
	}
	now := time.Now()

	s.mu.Lock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		s.mu.Unlock()
		return domain.MatchmakingStatusResponse{}, errors.New("player not found")
	}
	if req.HeroID != "" {
		p.SelectedHeroID = req.HeroID
	}

	unitMembers := []string{p.PlayerID}
	formationID := req.FormationID
	if req.RoomID != "" {
		if rm, exists := s.rooms[req.RoomID]; exists && rm.Status == "waiting" {
			if formationID == "" {
				formationID = rm.FormationID
			}
			inRoom := false
			for _, m := range rm.Members {
				if m.PlayerID == p.PlayerID {
					inRoom = true
				}
			}
			if inRoom && len(rm.Members) > 0 && len(rm.Members) <= 5 {
				unitMembers = make([]string, 0, len(rm.Members))
				for _, m := range rm.Members {
					unitMembers = append(unitMembers, m.PlayerID)
				}
			}
		}
	}
	if mode == "duel_1v1" && len(unitMembers) > 1 {
		s.mu.Unlock()
		return domain.MatchmakingStatusResponse{}, errors.New("duel_1v1 matchmaking only accepts solo players")
	}

	// 清理该单位成员的旧队列记录与旧匹配票据
	s.pruneExpiredMatchedLocked(now)
	for _, pid := range unitMembers {
		s.removePlayerFromQueueLocked(pid)
		delete(s.mmMatched, pid)
	}
	s.seq++
	s.mmQueues[mode] = append(s.mmQueues[mode], &mmUnit{
		unitID:      fmt.Sprintf("mm_%d", s.seq),
		mode:        mode,
		formationID: formationID,
		playerIDs:   unitMembers,
		enqueuedAt:  now,
	})
	s.mu.Unlock()

	// 立刻尝试撮合一次
	s.tryFlushMatchmaking(mode, now)
	return s.GetMatchmakingStatus(req.PlayerID, now), nil
}

func (s *PlatformService) CancelMatchmaking(playerID string) domain.MatchmakingStatusResponse {
	s.mu.Lock()
	s.removePlayerFromQueueLocked(playerID)
	delete(s.mmMatched, playerID)
	s.mu.Unlock()
	return domain.MatchmakingStatusResponse{Ok: true, Status: "idle", Message: "已取消匹配"}
}

func (s *PlatformService) GetMatchmakingStatus(playerID string, now time.Time) domain.MatchmakingStatusResponse {
	// 轮询时顺带按当前等待时长触发一次动态扩窗撮合（0 后台协程泄漏）
	s.mu.Lock()
	var queuedMode string
	for m, units := range s.mmQueues {
		for _, u := range units {
			if slices.Contains(u.playerIDs, playerID) {
				queuedMode = m
				break
			}
		}
		if queuedMode != "" {
			break
		}
	}
	s.mu.Unlock()
	if queuedMode != "" {
		s.tryFlushMatchmaking(queuedMode, now)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneExpiredMatchedLocked(now)
	if g, ok := s.mmMatched[playerID]; ok {
		return domain.MatchmakingStatusResponse{
			Ok:           true,
			Status:       "matched",
			Mode:         g.mode,
			RoomID:       g.roomID,
			MatchID:      g.matchID,
			BattleTicket: g.battleTicket,
			BattleWsUrl:  g.battleWsUrl,
			Message:      "匹配成功，正在进入战局！",
		}
	}
	for m, units := range s.mmQueues {
		totalQueued := 0
		var myUnit *mmUnit
		for _, u := range units {
			totalQueued += len(u.playerIDs)
			if slices.Contains(u.playerIDs, playerID) {
				myUnit = u
			}
		}
		if myUnit != nil {
			waited := int(now.Sub(myUnit.enqueuedAt).Seconds())
			if waited < 0 {
				waited = 0
			}
			return domain.MatchmakingStatusResponse{
				Ok:            true,
				Status:        "queued",
				Mode:          m,
				WaitedSec:     waited,
				QueuedPlayers: totalQueued,
				TargetPlayers: targetMatchPlayers(m),
				Message:       fmt.Sprintf("正在匹配 %s（已等待 %ds，人数 %d/%d）", m, waited, totalQueued, targetMatchPlayers(m)),
			}
		}
	}
	return domain.MatchmakingStatusResponse{Ok: true, Status: "idle"}
}

func (s *PlatformService) pruneExpiredMatchedLocked(now time.Time) {
	for pid, g := range s.mmMatched {
		if now.Sub(g.matchedAt) > matchGrantTTL {
			delete(s.mmMatched, pid)
		}
	}
}

func (s *PlatformService) removePlayerFromQueueLocked(playerID string) {
	for mode, units := range s.mmQueues {
		kept := units[:0]
		for _, u := range units {
			if !slices.Contains(u.playerIDs, playerID) {
				kept = append(kept, u)
			}
		}
		s.mmQueues[mode] = kept
	}
}

// tryFlushMatchmaking 按动态扩窗规则成局并向战斗服建房签票：
// - duel_1v1: 满 2 人立即开
// - coop/skill_clone/guard_furnace: 满 5 人立即开；等满 8s >=2 人开；等满 15s 单人也兜底开
// - doufa/polarity_doufa: 满 10 人（5v5）立即开；等满 8s 任意偶数 2v2..4v4（不可拆小队平衡分边）开；等满 15s >=2 人（1v1）开
func (s *PlatformService) tryFlushMatchmaking(mode string, now time.Time) {
	s.mu.Lock()
	units := s.mmQueues[mode]
	if len(units) == 0 {
		s.mu.Unlock()
		return
	}
	oldestWait := now.Sub(units[0].enqueuedAt).Seconds()
	var pickedUnits []*mmUnit
	var orderedPlayerIDs []string // 斗法按偶数下标 team 0、奇数下标 team 1 交替排列，保证不可拆小队恒同队！

	if mode == "duel_1v1" {
		if len(units) < 2 {
			s.mu.Unlock()
			return
		}
		pickedUnits = []*mmUnit{units[0], units[1]}
		orderedPlayerIDs = []string{units[0].playerIDs[0], units[1].playerIDs[0]}
	} else if isDoufaQueueMode(mode) {
		var side0, side1 []*mmUnit
		pickedUnits, side0, side1 = planBalancedDoufaUnits(units, oldestWait)
		if len(pickedUnits) == 0 {
			s.mu.Unlock()
			return
		}
		var s0IDs, s1IDs []string
		for _, u := range side0 {
			s0IDs = append(s0IDs, u.playerIDs...)
		}
		for _, u := range side1 {
			s1IDs = append(s1IDs, u.playerIDs...)
		}
		// 交错排列为 [s0[0], s1[0], s0[1], s1[1], ...]，与战斗服 ExpectedPlayerIDs[i%2] 100% 确定性对齐
		for i := 0; i < len(s0IDs) || i < len(s1IDs); i++ {
			if i < len(s0IDs) {
				orderedPlayerIDs = append(orderedPlayerIDs, s0IDs[i])
			}
			if i < len(s1IDs) {
				orderedPlayerIDs = append(orderedPlayerIDs, s1IDs[i])
			}
		}
	} else {
		// 合作 / 克隆 / 护炉：贪心拼满 <=5 人
		total := 0
		for _, u := range units {
			if total+len(u.playerIDs) <= 5 {
				pickedUnits = append(pickedUnits, u)
				total += len(u.playerIDs)
			}
		}
		minNeed := 5
		if oldestWait >= 15 {
			minNeed = 1
		} else if oldestWait >= 8 {
			minNeed = 2
		}
		if total < minNeed {
			s.mu.Unlock()
			return
		}
		for _, u := range pickedUnits {
			orderedPlayerIDs = append(orderedPlayerIDs, u.playerIDs...)
		}
	}

	// 从队列摘除已选中单位并创建临时房间
	pickedSet := make(map[string]bool, len(pickedUnits))
	formationID := ""
	for _, u := range pickedUnits {
		pickedSet[u.unitID] = true
		if formationID == "" && u.formationID != "" {
			formationID = u.formationID
		}
	}
	remaining := units[:0]
	for _, u := range units {
		if !pickedSet[u.unitID] {
			remaining = append(remaining, u)
		}
	}
	s.mmQueues[mode] = remaining

	rot := s.GetCurrentRotation(now)
	s.seq++
	roomID := fmt.Sprintf("room_mm_%d_%s", s.seq, randomHex(3))
	roomCode := "M" + randomHex(2)
	members := make([]domain.RoomMember, 0, len(orderedPlayerIDs))
	for _, pid := range orderedPlayerIDs {
		if p, ok := s.players[pid]; ok {
			members = append(members, buildRoomMember(p))
		}
	}
	if len(members) == 0 {
		s.mu.Unlock()
		return
	}
	cloneWeapon := ""
	if mode == "skill_clone" {
		cloneWeapon = rot.CloneWeaponID
	}
	room := &domain.RoomView{
		RoomID:                 roomID,
		RoomCode:               roomCode,
		HostPlayerID:           members[0].PlayerID,
		Mode:                   mode,
		MaxPlayers:             targetMatchPlayers(mode),
		Status:                 "waiting",
		FormationID:            formationID,
		WeeklyAffixID:          rot.WeeklyAffixID,
		CloneWeaponID:          cloneWeapon,
		SharedRoomThemeID:      "theme_daoist_courtyard_default",
		SharedThemeCombatBonus: 0,
		Members:                members,
	}
	recomputeTeamSharedTheme(room)
	s.rooms[roomID] = room
	s.roomByCode[roomCode] = roomID
	hostID := members[0].PlayerID
	s.mu.Unlock()

	startResp, err := s.StartRoom(domain.StartRoomRequest{PlayerID: hostID, RoomID: roomID})
	if err != nil {
		// 战斗服不可达时把单位放回队首避免丢票
		s.mu.Lock()
		s.mmQueues[mode] = append(pickedUnits, s.mmQueues[mode]...)
		delete(s.rooms, roomID)
		delete(s.roomByCode, roomCode)
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	for _, g := range startResp.PlayerGrants {
		s.mmMatched[g.PlayerID] = mmMatchedGrant{
			mode:         mode,
			roomID:       roomID,
			matchID:      startResp.MatchID,
			battleTicket: g.BattleTicket,
			battleWsUrl:  g.BattleWsUrl,
			matchedAt:    now,
		}
	}
	s.incEventLocked("matchmaking_matched")
	s.mu.Unlock()
}

// planBalancedDoufaUnits 简化版不可拆小队平衡分边（对齐 PvpTeamMatchPlanner 思想）：
// 优先凑齐每侧 targetPerSide 人（5v5；8s 后放宽到 4v4/3v3/2v2；15s 后放宽到 1v1），绝不拆分同一小队。
func planBalancedDoufaUnits(units []*mmUnit, oldestWaitSec float64) (picked, side0, side1 []*mmUnit) {
	minPerSide := 5
	if oldestWaitSec >= 15 {
		minPerSide = 1
	} else if oldestWaitSec >= 8 {
		minPerSide = 2
	}
	for perSide := 5; perSide >= minPerSide; perSide-- {
		s0, s1, ok := packTwoEqualSides(units, perSide)
		if ok {
			picked = append(picked, s0...)
			picked = append(picked, s1...)
			return picked, s0, s1
		}
	}
	return nil, nil, nil
}

func packTwoEqualSides(units []*mmUnit, perSide int) (side0, side1 []*mmUnit, ok bool) {
	// 轻量回溯挑选两支各占 perSide 人的不可拆子集（队列通常很小，限制扫描前 14 个单位保证微秒级）
	limit := minInt(len(units), 14)
	used := make([]bool, limit)
	var findSubset func(start, rem int, acc []*mmUnit) ([]*mmUnit, bool)
	findSubset = func(start, rem int, acc []*mmUnit) ([]*mmUnit, bool) {
		if rem == 0 {
			return append([]*mmUnit(nil), acc...), true
		}
		for i := start; i < limit; i++ {
			if used[i] || len(units[i].playerIDs) > rem {
				continue
			}
			used[i] = true
			if res, found := findSubset(i+1, rem-len(units[i].playerIDs), append(acc, units[i])); found {
				return res, true
			}
			used[i] = false
		}
		return nil, false
	}
	s0, ok0 := findSubset(0, perSide, nil)
	if !ok0 {
		return nil, nil, false
	}
	s1, ok1 := findSubset(0, perSide, nil)
	if !ok1 {
		return nil, nil, false
	}
	return s0, s1, true
}
