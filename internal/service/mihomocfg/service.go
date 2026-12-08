// Package mihomocfg provides shared business logic for reading, validating, saving,
// patching, and managing base and per-user custom Mihomo routing configurations.
package mihomocfg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	configsRepo "github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/utils"
)

// ValidationIssue is one structured validation error returned by Validate.
type ValidationIssue struct {
	Code         string
	Message      string
	ConflictName string
}

// ConfigView is a loaded base or custom Mihomo configuration converted to draft indices.
type ConfigView struct {
	Scope              string // "base" | "custom"
	ConfigID           int64
	UserID             *int64
	Revision           int64
	AssignedInboundIDs []int64
	Draft              mihomo.ConfigDraft
}

// SaveResult reports the persisted scope, config_id, revision, and whether content changed.
type SaveResult struct {
	Scope           string
	ConfigID        int64
	UserID          *int64
	Revision        int64
	Changed         bool
	CurrentRevision int64 // populated on entity.ErrRevisionMismatch
}

// PatchInput carries optional fields to overlay onto an existing Mihomo configuration.
type PatchInput struct {
	HideGlobal            *bool
	BlockUnsupportedUDP   *bool
	InboundAliases        map[int64]string // nil => preserve existing; empty non-nil => clear
	Groups                *[]mihomo.GroupDraft
	Rules                 *[]mihomo.RuleDraft
	Providers             *[]mihomo.RuleProvider
	BaseYAML              *string
	ProfileTitle          *string
	Filename              *string
	ProfileUpdateInterval *int
	ProxiesInterval       *int
}

// Service coordinates Mihomo configuration read/write/validate operations.
type Service struct {
	configs configsStore
	routing routingStore
	users   usersStore
}

// New builds a mihomocfg Service.
func New(configs configsStore, routing routingStore, users usersStore) *Service {
	return &Service{configs: configs, routing: routing, users: users}
}

// Get loads the base config (userID == nil) or a user's custom config. When fallbackToBase
// is true and the user has no custom config, the base config is returned instead.
func (s *Service) Get(ctx context.Context, userID *int64, fallbackToBase bool) (ConfigView, error) {
	stored, version, err := s.routing.EditorProfile(ctx, userID)
	if err != nil {
		return ConfigView{}, fmt.Errorf("routing.EditorProfile: %w", err)
	}

	scope := "base"

	if userID != nil {
		if version.ID == 0 {
			if !fallbackToBase {
				return ConfigView{}, entity.ErrUserConfigNotFound
			}

			stored, version, err = s.routing.EditorProfile(ctx, nil)
			if err != nil {
				return ConfigView{}, fmt.Errorf("routing.EditorProfile base fallback: %w", err)
			}
		} else {
			scope = "custom"
		}
	}

	var assigned []int64

	if userID != nil {
		u, err := s.users.Get(ctx, *userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrUserNotFound) {
				return ConfigView{}, entity.ErrUserNotFound
			}

			return ConfigView{}, fmt.Errorf("users.Get: %w", err)
		}

		assigned = make([]int64, 0, len(u.Connections))
		for _, c := range u.Connections {
			assigned = append(assigned, c.InboundID)
		}
	}

	view := ConfigView{
		Scope:              scope,
		ConfigID:           version.ID,
		Revision:           version.Revision,
		AssignedInboundIDs: assigned,
		Draft:              storedToDraft(stored),
	}

	if scope == "custom" {
		view.UserID = userID
	}

	return view, nil
}

// Validate runs all in-memory Mihomo validators and a read-only database check of
// inbound references and alias collisions without mutating SQLite.
func (s *Service) Validate(ctx context.Context, draft mihomo.ConfigDraft) ([]ValidationIssue, error) {
	var issues []ValidationIssue

	addErr := func(err error) {
		if err == nil {
			return
		}

		issues = append(issues, classifyValidationErr(err))
	}

	addErr(mihomo.ValidateBaseYAML(draft.BaseYAML))
	addErr(mihomo.ValidateProxyGroups(draft.Groups))
	addErr(mihomo.ValidateRoutingRules(draft.Rules, len(draft.Groups), len(draft.Providers)))
	addErr(mihomo.ValidateRuleProviders(draft.Providers))

	// Check duplicate provider names (enforced by DB UNIQUE constraint on save).
	seenProv := make(map[string]bool, len(draft.Providers))
	for _, p := range draft.Providers {
		if p.Name != "" && seenProv[p.Name] {
			issues = append(issues, ValidationIssue{
				Code:         "provider_name_taken",
				Message:      "duplicate rule-provider name",
				ConflictName: p.Name,
			})

			break
		}

		seenProv[p.Name] = true
	}

	// Only run UDP guard when groups and rules are structurally valid (avoids out-of-range group_idx panics).
	if len(issues) == 0 {
		addErr(mihomo.ValidateUDPGuards(draft))
	}

	addErr(mihomo.ValidateProfile(draft.Profile))

	// Validate alias string format.
	for id, name := range draft.InboundAliases {
		if id <= 0 {
			addErr(mihomo.ErrInboundAliasRef)
			break
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" || strings.ContainsAny(trimmed, ",\r\n") {
			addErr(mihomo.ErrInboundAliasInvalid)
			break
		}
	}

	if err := s.routing.ValidateInboundAliases(ctx, draft); err != nil {
		if isDomainValidationErr(err) {
			addErr(err)
		} else {
			return nil, fmt.Errorf("routing.ValidateInboundAliases: %w", err)
		}
	}

	return issues, nil
}

// Save validates and atomically replaces the base or a user's custom Mihomo config.
func (s *Service) Save(ctx context.Context, userID *int64, expectedRevision *int64, draft mihomo.ConfigDraft) (SaveResult, error) {
	if err := validateDraftStrict(draft); err != nil {
		return SaveResult{}, err
	}

	var (
		configID int64
		scope    string
		err      error
	)

	if userID == nil || *userID == 0 {
		scope = "base"

		configID, err = s.configs.EnsureBaseConfigID(ctx, entity.ConfigKindMihomo)
		if err != nil {
			return SaveResult{}, fmt.Errorf("configs.EnsureBaseConfigID: %w", err)
		}
	} else {
		scope = "custom"

		var ok bool

		configID, ok, err = s.configs.UserConfigID(ctx, *userID, entity.ConfigKindMihomo)
		if err != nil {
			return SaveResult{}, fmt.Errorf("configs.UserConfigID: %w", err)
		}

		if !ok {
			return SaveResult{}, entity.ErrUserConfigNotFound
		}
	}

	newRev, changed, err := s.routing.SaveMihomoConfigIfRevision(ctx, configID, expectedRevision, draft)
	if err != nil {
		if errors.Is(err, entity.ErrRevisionMismatch) {
			return SaveResult{
				Scope:           scope,
				ConfigID:        configID,
				UserID:          userID,
				CurrentRevision: newRev,
			}, entity.ErrRevisionMismatch
		}

		return SaveResult{}, err
	}

	return SaveResult{
		Scope:    scope,
		ConfigID: configID,
		UserID:   userID,
		Revision: newRev,
		Changed:  changed,
	}, nil
}

// Patch loads the target config, overlays non-nil fields from patch, and saves atomically.
func (s *Service) Patch(ctx context.Context, userID *int64, expectedRevision *int64, patch PatchInput) (SaveResult, error) {
	cur, err := s.Get(ctx, userID, false)
	if err != nil {
		return SaveResult{}, err
	}

	draft := cur.Draft

	if patch.HideGlobal != nil {
		draft.Profile.HideGlobal = *patch.HideGlobal
	}

	if patch.BlockUnsupportedUDP != nil {
		draft.Profile.BlockUnsupportedUDP = *patch.BlockUnsupportedUDP
	}

	if patch.InboundAliases != nil {
		draft.InboundAliases = patch.InboundAliases
	}

	if patch.Groups != nil {
		draft.Groups = *patch.Groups
	}

	if patch.Rules != nil {
		draft.Rules = *patch.Rules
	}

	if patch.Providers != nil {
		draft.Providers = *patch.Providers
	}

	if patch.BaseYAML != nil {
		draft.BaseYAML = *patch.BaseYAML
	}

	if patch.ProfileTitle != nil {
		draft.Profile.Title = strings.TrimSpace(*patch.ProfileTitle)
	}

	if patch.Filename != nil {
		draft.Profile.Filename = strings.TrimSpace(*patch.Filename)
	}

	if patch.ProfileUpdateInterval != nil {
		draft.Profile.UpdateInterval = *patch.ProfileUpdateInterval
	}

	if patch.ProxiesInterval != nil {
		draft.Profile.ProxiesInterval = *patch.ProxiesInterval
	}

	return s.Save(ctx, userID, expectedRevision, draft)
}

// ListCustoms lists base and per-user custom Mihomo config metadata.
func (s *Service) ListCustoms(ctx context.Context) (*configsRepo.ConfigMeta, []configsRepo.ConfigMeta, error) {
	return s.configs.ListConfigMeta(ctx, entity.ConfigKindMihomo)
}

// CreateCustom clones the base Mihomo config into a personal custom config for userID.
func (s *Service) CreateCustom(ctx context.Context, userID int64) (configID, revision int64, err error) {
	id, err := s.configs.CreateUserConfig(ctx, userID, entity.ConfigKindMihomo)
	if err != nil {
		return 0, 0, err
	}

	return id, 1, nil
}

// DeleteCustom removes userID's personal custom Mihomo config.
func (s *Service) DeleteCustom(ctx context.Context, userID int64) error {
	return s.configs.DeleteUserConfig(ctx, userID, entity.ConfigKindMihomo)
}

// ---- helpers ----------------------------------------------------------------

func validateDraftStrict(draft mihomo.ConfigDraft) error {
	if err := mihomo.ValidateBaseYAML(draft.BaseYAML); err != nil {
		return err
	}

	if err := mihomo.ValidateProxyGroups(draft.Groups); err != nil {
		return err
	}

	if err := mihomo.ValidateRoutingRules(draft.Rules, len(draft.Groups), len(draft.Providers)); err != nil {
		return err
	}

	if err := mihomo.ValidateRuleProviders(draft.Providers); err != nil {
		return err
	}

	if err := mihomo.ValidateUDPGuards(draft); err != nil {
		return err
	}

	if err := mihomo.ValidateProfile(draft.Profile); err != nil {
		return err
	}

	for id, name := range draft.InboundAliases {
		if id <= 0 {
			return mihomo.ErrInboundAliasRef
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" || strings.ContainsAny(trimmed, ",\r\n") {
			return mihomo.ErrInboundAliasInvalid
		}
	}

	return nil
}

func storedToDraft(stored mihomo.SubscriptionProfile) mihomo.ConfigDraft {
	groupIdx := make(map[int64]int, len(stored.Groups))
	for i, g := range stored.Groups {
		groupIdx[g.ID] = i
	}

	provIdx := make(map[int64]int, len(stored.Providers))
	for i, rp := range stored.Providers {
		provIdx[rp.ID] = i
	}

	groups := make([]mihomo.GroupDraft, 0, len(stored.Groups))
	for _, g := range stored.Groups {
		members := make([]mihomo.RefDraft, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, policyRefToDraft(m, groupIdx))
		}

		groups = append(groups, mihomo.GroupDraft{
			Name:      g.Name,
			Type:      g.Type,
			URL:       g.URL,
			Interval:  g.Interval,
			Tolerance: g.Tolerance,
			Lazy:      g.Lazy,
			Members:   members,
		})
	}

	rules := make([]mihomo.RuleDraft, 0, len(stored.Rules))
	for _, r := range stored.Rules {
		rules = append(rules, routingRuleToDraft(r, groupIdx, provIdx))
	}

	provs := make([]mihomo.RuleProvider, len(stored.Providers))
	copy(provs, stored.Providers)

	aliases := make(map[int64]string, len(stored.InboundAliases))
	for id, name := range stored.InboundAliases {
		aliases[id] = name
	}

	return mihomo.ConfigDraft{
		InboundAliases: aliases,
		Groups:         groups,
		Rules:          rules,
		Providers:      provs,
		BaseYAML:       stored.BaseYAML,
		Profile:        stored.Profile,
	}
}

func policyRefToDraft(ref mihomo.PolicyRef, groupIdx map[int64]int) mihomo.RefDraft {
	d := mihomo.RefDraft{
		Kind:  ref.Kind,
		Alias: ref.Alias,
	}

	if ref.Kind == mihomo.PolicyInbound && ref.InboundID != nil {
		d.InboundID = utils.Ptr(*ref.InboundID)
	}

	if ref.Kind == mihomo.PolicyGroup && ref.GroupID != nil {
		if idx, ok := groupIdx[*ref.GroupID]; ok {
			d.GroupIdx = utils.Ptr(idx)
		}
	}

	return d
}

func routingRuleToDraft(r mihomo.RoutingRule, groupIdx, provIdx map[int64]int) mihomo.RuleDraft {
	d := mihomo.RuleDraft{
		Type:      r.Type,
		Value:     r.Value,
		NoResolve: r.NoResolve,
	}

	if r.Target != nil {
		t := policyRefToDraft(*r.Target, groupIdx)
		d.Target = &t
	}

	if r.ProviderID != nil {
		if idx, ok := provIdx[*r.ProviderID]; ok {
			d.ProviderIdx = utils.Ptr(idx)
		}
	}

	if len(r.Children) > 0 {
		d.Children = make([]mihomo.RuleDraft, 0, len(r.Children))
		for _, c := range r.Children {
			d.Children = append(d.Children, routingRuleToDraft(c, groupIdx, provIdx))
		}
	}

	return d
}

// ClassifyValidationErr turns any known mihomo validation sentinel into a structured issue.
func ClassifyValidationErr(err error) (ValidationIssue, bool) {
	if !isDomainValidationErr(err) {
		return ValidationIssue{}, false
	}

	return classifyValidationErr(err), true
}

func isDomainValidationErr(err error) bool {
	var conflict mihomo.AliasConflict
	if errors.As(err, &conflict) {
		return true
	}

	return errors.Is(err, mihomo.ErrUDPGuardPass) ||
		errors.Is(err, mihomo.ErrMemberAliasConflict) ||
		errors.Is(err, mihomo.ErrInboundAliasInvalid) ||
		errors.Is(err, mihomo.ErrInboundAliasRef) ||
		errors.Is(err, mihomo.ErrAliasProxyConflict) ||
		errors.Is(err, mihomo.ErrAliasGroupConflict) ||
		errors.Is(err, mihomo.ErrAliasReserved) ||
		errors.Is(err, mihomo.ErrGroupNameEmpty) ||
		errors.Is(err, mihomo.ErrGroupNameInvalid) ||
		errors.Is(err, mihomo.ErrGroupNameTaken) ||
		errors.Is(err, mihomo.ErrGroupUnknownType) ||
		errors.Is(err, mihomo.ErrGroupNoMembers) ||
		errors.Is(err, mihomo.ErrGroupCycle) ||
		errors.Is(err, mihomo.ErrGroupFieldNotAllowed) ||
		errors.Is(err, mihomo.ErrBadRef) ||
		errors.Is(err, mihomo.ErrGroupRefRange) ||
		errors.Is(err, mihomo.ErrUnknownRuleType) ||
		errors.Is(err, mihomo.ErrMatchNotLast) ||
		errors.Is(err, mihomo.ErrRuleValueRequired) ||
		errors.Is(err, mihomo.ErrRuleValueInvalid) ||
		errors.Is(err, mihomo.ErrRulePayloadNotAllowed) ||
		errors.Is(err, mihomo.ErrNoResolveUnsupported) ||
		errors.Is(err, mihomo.ErrProviderRefRange) ||
		errors.Is(err, mihomo.ErrChildrenNotAllowed) ||
		errors.Is(err, mihomo.ErrNotArity) ||
		errors.Is(err, mihomo.ErrLogicalArity) ||
		errors.Is(err, mihomo.ErrMatchChild) ||
		errors.Is(err, mihomo.ErrTargetRequired) ||
		errors.Is(err, mihomo.ErrChildTarget) ||
		errors.Is(err, mihomo.ErrRuleDepthExceeded) ||
		errors.Is(err, mihomo.ErrProviderNameEmpty) ||
		errors.Is(err, mihomo.ErrProviderNameInvalid) ||
		errors.Is(err, mihomo.ErrProviderBadSource) ||
		errors.Is(err, mihomo.ErrProviderBadBehavior) ||
		errors.Is(err, mihomo.ErrProviderBadFormat) ||
		errors.Is(err, mihomo.ErrProviderURLEmpty) ||
		errors.Is(err, mihomo.ErrProviderURLInvalid) ||
		errors.Is(err, mihomo.ErrProviderAuthoredURLSet) ||
		errors.Is(err, mihomo.ErrProviderAuthoredNeedsMatchers) ||
		errors.Is(err, mihomo.ErrProviderMatcherUnsupported) ||
		errors.Is(err, mihomo.ErrBaseYAMLInvalid) ||
		errors.Is(err, mihomo.ErrBaseYAMLTooLarge) ||
		errors.Is(err, mihomo.ErrGeneratedKeyPresent) ||
		errors.Is(err, mihomo.ErrProfileTitleEmpty) ||
		errors.Is(err, mihomo.ErrProfileFilenameEmpty) ||
		errors.Is(err, mihomo.ErrProfileFilenameInvalid) ||
		errors.Is(err, mihomo.ErrProfileUpdateIntervalInvalid) ||
		errors.Is(err, mihomo.ErrProfileProxiesIntervalInvalid) ||
		errors.Is(err, entity.ErrRuleProviderNameTaken)
}

func classifyValidationErr(err error) ValidationIssue {
	var conflict mihomo.AliasConflict
	if errors.As(err, &conflict) {
		return ValidationIssue{
			Code:         "alias_conflict",
			Message:      conflict.Err.Error(),
			ConflictName: conflict.Name,
		}
	}

	return ValidationIssue{
		Code:    "validation_error",
		Message: err.Error(),
	}
}
