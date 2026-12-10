package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
)

func TestBoundedTokensMatchedGrantsAndFinishedRooms(t *testing.T) {
	svc, err := NewPlatformService(Config{})
	if err != nil {
		t.Fatalf("new platform service: %v", err)
	}

	// 1. 同一账号多次登录替换旧 token，tokenToPlayer 始终只有 1 条活跃会话映射
	var tokens []string
	for i := 0; i < 5; i++ {
		resp := svc.Login(domain.LoginRequest{
			PlatformID: "steam",
			DeviceID:   "soak_u1",
			Nickname:   "玄明",
		})
		tokens = append(tokens, resp.SessionToken)
	}
	svc.mu.Lock()
	tokenCount := len(svc.tokenToPlayer)
	svc.mu.Unlock()
	if tokenCount != 1 {
		t.Fatalf("expected re-login to evict prior tokens leaving 1, got %d (tokens=%v)", tokenCount, tokens)
	}

	// 2. 过期 mmMatched 票据在 GetMatchmakingStatus 时自动回收
	now := time.Now()
	svc.mu.Lock()
	svc.mmMatched["p_stale"] = mmMatchedGrant{
		mode:      "coop",
		roomID:    "r_old",
		matchID:   "m_old",
		matchedAt: now.Add(-matchGrantTTL - time.Minute),
	}
	svc.mu.Unlock()
	st := svc.GetMatchmakingStatus("p_stale", now)
	if st.Status != "idle" {
		t.Fatalf("expired mmMatched grant must revert to idle, got %+v", st)
	}

	// 3. 结算后的 finished 房间及时注销房号并按上限裁剪冷房间
	host := svc.Login(domain.LoginRequest{PlatformID: "steam", DeviceID: "host_1"}).Profile.PlayerID
	activeRm, err := svc.CreateRoom(domain.CreateRoomRequest{PlayerID: host, Mode: "coop", MaxPlayers: 5})
	if err != nil {
		t.Fatalf("create active room: %v", err)
	}
	for i := 0; i < maxRetainedFinishedRooms+6; i++ {
		rm, err := svc.CreateRoom(domain.CreateRoomRequest{PlayerID: host, Mode: "coop", MaxPlayers: 5})
		if err != nil {
			t.Fatalf("create room %d: %v", i, err)
		}
		res := svc.HandleSettlementCallback(domain.SettlementCallbackRequest{
			MatchID: fmt.Sprintf("m_fin_%d", i),
			RoomID:  rm.RoomID,
			Mode:    "coop",
		})
		if !res.Ok {
			t.Fatalf("settle room %d failed", i)
		}
	}
	svc.mu.Lock()
	_, activeStillPresent := svc.rooms[activeRm.RoomID]
	finishedTracked := len(svc.finishedRoomIDs)
	roomsCount := len(svc.rooms)
	codesCount := len(svc.roomByCode)
	svc.mu.Unlock()
	if !activeStillPresent || finishedTracked != maxRetainedFinishedRooms || roomsCount != maxRetainedFinishedRooms+1 || codesCount != 1 {
		t.Fatalf("finished room cleanup mismatch: active=%v finished=%d rooms=%d codes=%d", activeStillPresent, finishedTracked, roomsCount, codesCount)
	}
}
