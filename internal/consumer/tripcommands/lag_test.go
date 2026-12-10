package tripcommands

import (
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kadm"
)

const (
	testLagGroup = "group"
	testLagTopic = "commands"
)

func TestTopicLag(t *testing.T) {
	groups := kadm.DescribedGroupLags{testLagGroup: {Lag: kadm.GroupLag{testLagTopic: {0: {Lag: 3}, 1: {Lag: 4}}}}}
	got, err := topicLag(groups, testLagGroup, testLagTopic)
	if err != nil || got != 7 {
		t.Errorf("lag = %d, error = %v; want 7", got, err)
	}
	groups[testLagGroup].Lag[testLagTopic][1] = kadm.GroupMemberLag{Lag: -1, Err: errors.New("unavailable")}
	if _, err := topicLag(groups, testLagGroup, testLagTopic); err == nil {
		t.Error("expected partition error")
	}
	if _, err := topicLag(groups, testLagGroup, "missing"); err == nil {
		t.Error("expected missing topic error")
	}
}
