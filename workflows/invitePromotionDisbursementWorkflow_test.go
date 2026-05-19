package workflows

import (
	"testing"
)

// TestParseInviteTransactionId 守住 transaction id 反解的边界 —— compensate 时这是定位 user_invitation_stat 行的唯一依据，
// 解析出错就会导致 disbursed 标志位无法回滚，下一轮 scheduler 永远不会再补发奖
func TestParseInviteTransactionId(t *testing.T) {
	type want struct {
		inviteeId   int64
		inviterId   int64
		recipientId int64
		currency    string
		ok          bool
	}

	cases := []struct {
		name string
		in   string
		want want
	}{
		{
			name: "happy path inviter",
			in:   "[12-34]-34-CNY",
			want: want{inviteeId: 12, inviterId: 34, recipientId: 34, currency: "CNY", ok: true},
		},
		{
			name: "happy path invitee",
			in:   "[12-34]-12-USDT",
			want: want{inviteeId: 12, inviterId: 34, recipientId: 12, currency: "USDT", ok: true},
		},
		{
			name: "currency with dash",
			// scheduler 实际不会拼出这种货币代码，但解析时应优雅吃下后缀
			in:   "[1-2]-3-BRL-V2",
			want: want{inviteeId: 1, inviterId: 2, recipientId: 3, currency: "BRL-V2", ok: true},
		},
		{
			name: "missing right bracket",
			in:   "[12-34-12-CNY",
			want: want{ok: false},
		},
		{
			name: "missing left bracket",
			in:   "12-34]-12-CNY",
			want: want{ok: false},
		},
		{
			name: "no recipient",
			in:   "[1-2]-",
			want: want{ok: false},
		},
		{
			name: "no currency",
			in:   "[1-2]-3-",
			want: want{ok: false},
		},
		{
			name: "non-numeric ids",
			in:   "[abc-34]-12-CNY",
			want: want{ok: false},
		},
		{
			name: "empty inner",
			in:   "[]-3-CNY",
			want: want{ok: false},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inviteeId, inviterId, recipientId, currency, ok := parseInviteTransactionId(c.in)
			if ok != c.want.ok {
				t.Fatalf("ok mismatch: got %v want %v", ok, c.want.ok)
			}
			if !ok {
				return
			}
			if inviteeId != c.want.inviteeId ||
				inviterId != c.want.inviterId ||
				recipientId != c.want.recipientId ||
				currency != c.want.currency {
				t.Fatalf("parsed mismatch: got (%d,%d,%d,%q) want (%d,%d,%d,%q)",
					inviteeId, inviterId, recipientId, currency,
					c.want.inviteeId, c.want.inviterId, c.want.recipientId, c.want.currency)
			}
		})
	}
}
