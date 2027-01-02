package main

import "time"

type dashEvent struct {
	dashDetails
	Inventory      *dashInventory `json:"inventory,omitempty"`
	Mission        *dashMission   `json:"mission,omitempty"`
	Result         *dashResult    `json:"result,omitempty"`
	LocalSHA       string         `json:"localSha,omitempty"`
	RemoteSHA      string         `json:"remoteSha,omitempty"`
	PullRequest    string         `json:"pullRequest,omitempty"`
	TargetBranch   string         `json:"targetBranch,omitempty"`
	MergeCommit    string         `json:"mergeCommit,omitempty"`
	Release        string         `json:"release,omitempty"`
	Environment    string         `json:"environment,omitempty"`
	Version        int            `json:"version"`
	EventID        string         `json:"eventId"`
	RunID          string         `json:"runId"`
	Story          string         `json:"story"`
	Cycle          string         `json:"cycle"`
	Sequence       int            `json:"sequence,omitempty"`
	Timestamp      time.Time      `json:"timestamp,omitempty"`
	Type           string         `json:"type"`
	Revision       string         `json:"revision"`
	Actor          string         `json:"actor,omitempty"`
	Branch         string         `json:"branch,omitempty"`
	Worktree       string         `json:"worktree,omitempty"`
	Base           string         `json:"base,omitempty"`
	Phase          string         `json:"phase,omitempty"`
	Verdict        string         `json:"verdict,omitempty"`
	CI             string         `json:"ci,omitempty"`
	Integration    string         `json:"integration,omitempty"`
	Deployment     string         `json:"deployment,omitempty"`
	DecisionGroup  string         `json:"decisionGroup,omitempty"`
	DecisionID     string         `json:"decisionId,omitempty"`
	CausationID    string         `json:"causationId,omitempty"`
	Option         string         `json:"option,omitempty"`
	NextCycle      string         `json:"nextCycle,omitempty"`
	Question       string         `json:"question,omitempty"`
	Recommendation string         `json:"recommendation,omitempty"`
	Evidence       string         `json:"evidence,omitempty"`
	Message        string         `json:"message,omitempty"`
	Options        []string       `json:"options,omitempty"`
	DependsOn      []string       `json:"dependsOn,omitempty"`
	Completed      int            `json:"completed,omitempty"`
	Planned        int            `json:"planned,omitempty"`
}
type dashStory struct {
	Gaps                                                         []dashGap           `json:",omitempty"`
	LinkedDependencies                                           map[string]dashLink `json:",omitempty"`
	Corrections                                                  []string            `json:",omitempty"`
	Inventory                                                    *dashInventory      `json:",omitempty"`
	Dispositions                                                 map[string]int      `json:",omitempty"`
	Mission                                                      *dashMission        `json:",omitempty"`
	Result                                                       *dashResult         `json:",omitempty"`
	BalanceWarning                                               string              `json:",omitempty"`
	Inclusion                                                    *dashInclusion      `json:",omitempty"`
	lastReportedReview                                           *dashReview
	evidenceTrigger                                              string
	Wait                                                         *dashEvent `json:",omitempty"`
	LastCI                                                       *dashEvent `json:",omitempty"`
	LocalSHA, RemoteSHA, CIAction                                string
	CIFreshness, TargetSHA                                       string
	VerdictAt                                                    *time.Time  `json:",omitempty"`
	Review                                                       *dashReview `json:",omitempty"`
	PullRequest, TargetBranch, MergeCommit, Release, Environment string
	GitHubPulls                                                  []int
	RunID, Story, Cycle, Revision                                string
	Branch, Worktree, Base                                       string
	Phase, Actor, Session                                        string
	Verdict, VerdictCycle, VerdictRevision, VerdictEvidence      string
	CI, Integration, Deployment                                  string
	NextCycle, Message, Evidence                                 string
	Started, Updated                                             time.Time
	Completed, Planned                                           int
	DependsOn                                                    []string
	Decision                                                     *dashEvent
	History                                                      []dashEvent
}
type dashSnapshot struct {
	Reconciliation                     *dashReconciliation `json:",omitempty"`
	UnavailableSources                 []string            `json:",omitempty"`
	Workspace                          *dashWorkspace      `json:",omitempty"`
	Plan                               []dashPlanEntry     `json:",omitempty"`
	Subjects                           map[string]string   `json:",omitempty"`
	Delivery                           *deliveryOverview
	Notifications                      bool
	Disabled                           bool
	Stories                            []dashStory
	Warnings                           []string
	Alerts                             []string
	Generated                          time.Time
	Heartbeat                          time.Time
	RefreshSeconds, HealthCheckSeconds int
	Language                           string
}
