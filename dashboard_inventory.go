package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Inventory is an explicit journal contract. Display metadata in a plan or
// legacy tasks list never participates in the balance.
type dashInventory struct {
	Tasks []dashInventoryTask `json:"tasks"`
}

type dashInventoryTask struct {
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	Status    string          `json:"status"`
	DependsOn []string        `json:"dependsOn,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Transfer  *dashTaskTarget `json:"transfer,omitempty"`
}

// Transfers stay within one run so replay does not depend on log file order.
type dashTaskTarget struct {
	Story string `json:"story"`
	Cycle string `json:"cycle"`
	ID    string `json:"id"`
}

func (inv *dashInventory) counts() (done, total int) {
	for _, t := range inv.Tasks {
		if t.Status == "done" {
			done++
		}
	}
	return done, len(inv.Tasks)
}

func (t dashInventoryTask) disposed() bool {
	switch t.Status {
	case "deferred", "transferred", "cancelled":
		return true
	}
	return false
}

func (s *dashStory) projectInventory(inv *dashInventory) {
	s.Inventory, s.Dispositions = inv, nil
	if inv == nil {
		return
	}
	s.Completed, s.Planned = inv.counts()
	s.Dispositions = map[string]int{}
	for _, task := range inv.Tasks {
		if task.disposed() {
			s.Dispositions[task.Status]++
		}
	}
}

func (s *dashStory) changedScope(e dashEvent) bool {
	if e.Type == "revision.changed" {
		return true
	}
	if e.Type != "delivery.updated" {
		return false
	}
	changed := func(next, old string) bool { return next != "" && old != "" && next != old }
	// A repeated terminal observation with a new event ID denotes a new
	// attempt. A retry of the original ID is deduplicated at admission.
	return changed(e.PullRequest, s.PullRequest) || changed(e.TargetBranch, s.TargetBranch) ||
		changed(e.Base, s.TargetSHA) || (e.CI != "" && terminalCI(s.CI))
}

func (s *dashStory) nextInventory(e dashEvent, stories []dashStory) (*dashInventory, error) {
	prior := s.Inventory
	if e.Type == "cycle.started" {
		prior = nil
		if e.Inventory != nil && e.Mission == nil {
			return nil, errors.New("declare a checked mission with the inventory at cycle start")
		}
	} else if prior == nil && e.Inventory != nil {
		return nil, errors.New("opt into task inventory at cycle start")
	}
	if prior == nil && e.Inventory == nil {
		return nil, nil
	}
	if len(e.Tasks) > 0 {
		return nil, errors.New("use inventory.tasks only for inventory cycles")
	}
	// Later delivery observations cannot rewrite a closed balance. Compare
	// the scope if that session actually reopens to review another build.
	reopened := s.Session == "completed" && e.Type == "phase.changed" && e.Phase == "review.started"
	boundary := prior != nil && (reopened || s.Result == nil && s.changedScope(e))
	if e.Inventory == nil {
		if e.Type == "task.updated" || e.Completed != 0 || e.Planned != 0 {
			return nil, errors.New("supply the complete task inventory instead of counts")
		}
		if !boundary {
			return prior, nil
		}
		// With no explicit comparison, no active work can be presumed valid.
		next := &dashInventory{Tasks: slices.Clone(prior.Tasks)}
		for i, t := range next.Tasks {
			if !t.disposed() {
				next.Tasks[i].Status, next.Tasks[i].Reason = "pending", ""
			}
		}
		return next, nil
	}
	if e.Type != "cycle.started" && e.Type != "task.updated" && !boundary {
		return nil, errors.New("inventory requires a start, task update or change of scope")
	}
	if len(e.Inventory.Tasks) == 0 {
		return nil, errors.New("empty task inventory; use an explicit task-free mission instead")
	}
	done, total := e.Inventory.counts()
	if (e.Completed != 0 && e.Completed != done) || (e.Planned != 0 && e.Planned != total) {
		return nil, errors.New("inconsistent inventory totals")
	}
	if err := e.Inventory.compare(prior, boundary); err != nil {
		return nil, err
	}
	if err := e.checkTransfers(stories); err != nil {
		return nil, err
	}
	return e.Inventory, nil
}

func (inv *dashInventory) compare(prior *dashInventory, boundary bool) error {
	old := map[string]dashInventoryTask{}
	if prior != nil {
		for _, t := range prior.Tasks {
			old[t.ID] = t
		}
	}
	seen := map[string]bool{}
	for _, t := range inv.Tasks {
		if t.ID == "" || strings.TrimSpace(t.ID) != t.ID || seen[t.ID] || strings.TrimSpace(t.Label) == "" {
			return errors.New("missing or duplicate inventory task ID or missing label")
		}
		seen[t.ID] = true
		switch t.Status {
		case "pending", "running", "blocked", "decision", "done":
		case "cancelled", "deferred", "transferred":
			if strings.TrimSpace(t.Reason) == "" {
				return fmt.Errorf("explain the disposition of task %q", t.ID)
			}
		default:
			return fmt.Errorf("unknown inventory status for task %q", t.ID)
		}
		if (t.Status == "transferred") != (t.Transfer != nil) {
			return errors.New("only transferred tasks require a destination")
		}
		prev, existed := old[t.ID]
		if existed && prev.Label != t.Label {
			return fmt.Errorf("keep the identity of task %q; dispose it and add a new ID for different work", t.ID)
		}
		if boundary && t.Status == "done" && (prev.Status != "done" || !slices.Equal(t.DependsOn, prev.DependsOn) || strings.TrimSpace(t.Reason) == "") {
			return fmt.Errorf("justify unchanged completed task %q or reopen it", t.ID)
		}
	}
	for id := range old {
		if !seen[id] {
			return fmt.Errorf("missing task %q; retain it with an explicit disposition", id)
		}
	}
	for _, t := range inv.Tasks {
		for _, dep := range t.DependsOn {
			if dep == t.ID || !seen[dep] {
				return fmt.Errorf("invalid dependency for task %q", t.ID)
			}
		}
	}
	return nil
}

// Validate new edges against the inventory at this sequence. A later cycle
// at the destination must not invalidate an already recorded transfer.
func (e dashEvent) checkTransfers(stories []dashStory) error {
	previous := map[string]*dashTaskTarget{}
	index := map[dashTaskTarget]dashInventoryTask{}
	for i := range stories {
		s := &stories[i]
		if s.RunID != e.RunID || s.Inventory == nil {
			continue
		}
		for _, t := range s.Inventory.Tasks {
			if s.Story == e.Story {
				if s.Cycle == e.Cycle {
					previous[t.ID] = t.Transfer
				}
				continue
			}
			index[dashTaskTarget{s.Story, s.Cycle, t.ID}] = t
		}
	}
	for _, t := range e.Inventory.Tasks {
		index[dashTaskTarget{e.Story, e.Cycle, t.ID}] = t
	}
	for _, t := range e.Inventory.Tasks {
		if t.Transfer == nil {
			continue
		}
		if prior := previous[t.ID]; prior != nil && *prior == *t.Transfer {
			continue
		}
		seen := map[dashTaskTarget]bool{{e.Story, e.Cycle, t.ID}: true}
		for dest := t.Transfer; dest != nil; {
			if seen[*dest] {
				return errors.New("circular inventory task transfer")
			}
			seen[*dest] = true
			next, ok := index[*dest]
			if !ok || next.Status == "cancelled" {
				return errors.New("task transfer needs an existing destination in this run")
			}
			dest = next.Transfer
		}
	}
	return nil
}
