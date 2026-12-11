package gaffer

import (
	"context"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// MovePipelineOn is MovePipelinePartOn with no part in hand.
func (s *Service) MovePipelineOn(uid int64, id, key, stage string) (store.GafferOutcome, error) {
	return s.MovePipelinePartOn(uid, id, key, stage, "", "", 0)
}

// PlanOutcome asks the chosen provider for a session plan. The provider
// receives the typed objective and project name; a reply to an earlier
// proposal also carries that reply and a compact copy of what it answered.
func (s *Service) PlanOutcome(parent context.Context, p Principal, id string, in OutcomePlanInput) (OutcomePlan, error) {
	request, err := s.preparePlan(p, id, in)
	if err != nil {
		return OutcomePlan{}, err
	}
	ctx, done, err := s.begin(parent, p, id, 90*time.Second)
	if err != nil {
		return OutcomePlan{}, err
	}
	defer done()
	return s.executePlan(ctx, parent, p, request, func(string) {})
}

// IsWorkOrder is the cheap test that text is meant as a work order.
func IsWorkOrder(text string) bool {
	_, _, _, found := workOrderBlock(text)
	return found
}
