package harness

import "testing"

func TestPersonalMemoryMutationIntentRejectsNegatedPhrasings(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"请记住我喜欢自然光", true},
		{"把默认画风记下来", true},
		{"帮我保存偏好：默认画风写实", true},
		{"忘记我之前保存的偏好", true},
		{"删除记忆里关于餐厅的内容", true},
		{"别忘记明天叫我", false},
		{"不用记下来", false},
		{"这句话不用记下来，随口一说", false},
		{"没有说要删除记忆", false},
		{"我没记住密码", false},
		{"不要忘掉今天看过的稿子，先别改", false},
		{"不是要忘记，而是要保存偏好", true},
		{"普通聊天没有记忆操作", false},
	} {
		if got := personalMemoryMutationIntent(tc.text); got != tc.want {
			t.Errorf("personalMemoryMutationIntent(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}
