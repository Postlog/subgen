// Package config_schema implements the configSchema operation
// (GET /admin/api/config/mihomo/schema) — the static catalog the admin SPA renders its
// config UI from, built entirely from the mihomo catalogs (the single source).
package config_schema

import (
	"context"
	"sort"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/oas"
)

// Handler serves the (static) config schema, precomputed once.
type Handler struct {
	schema oas.ConfigSchemaOK
}

// New builds the handler, precomputing the schema once.
func New() *Handler { return &Handler{schema: build()} }

// ConfigSchema implements oas.Handler.
func (h *Handler) ConfigSchema(_ context.Context) (oas.ConfigSchemaRes, error) {
	s := h.schema
	return &s, nil
}

func build() oas.ConfigSchemaOK {
	categories := categoryKeys() // the same allowed set for items and destinations

	actions := make([]oas.ConfigSchemaOKActionsItem, 0, len(mihomo.BuiltinPolicyKinds()))
	for _, k := range mihomo.BuiltinPolicyKinds() {
		actions = append(actions, oas.ConfigSchemaOKActionsItem{
			Kind:              string(k),
			Label:             strings.ToUpper(string(k)),
			CanLiveInProvider: k.CanLiveInProxyProvider(),
		})
	}

	rules := make([]oas.ConfigSchemaOKRulesTypesItem, 0, len(mihomo.RuleTypeCatalog()))
	for t, o := range mihomo.RuleTypeCatalog() {
		item := oas.ConfigSchemaOKRulesTypesItem{
			Type:              t.String(),
			TakesProvider:     o.TakesProvider,
			SupportsNoResolve: o.SupportsNoResolve,
			IsMatch:           t.IsMatch(),
			IsLogical:         o.Logical,
			RequiresValue:     t.RequiresValue(),
			Destinations:      categories,
		}
		if o.MinChildren > 0 {
			item.MinChildren.SetTo(o.MinChildren)
		}

		if o.MaxChildren > 0 {
			item.MaxChildren.SetTo(o.MaxChildren)
		}

		if o.ValuePattern != "" {
			item.ValuePattern.SetTo(o.ValuePattern)
		}

		rules = append(rules, item)
	}

	sort.Slice(rules, func(i, j int) bool { return rules[i].Type < rules[j].Type })

	groups := make([]oas.ConfigSchemaOKProxyGroupTypesItem, 0, len(mihomo.ProxyGroupTypeCatalog()))
	for g, o := range mihomo.ProxyGroupTypeCatalog() {
		groups = append(groups, oas.ConfigSchemaOKProxyGroupTypesItem{
			Type: g.String(), UsesHealthCheck: o.UsesHealthCheck, UsesTolerance: o.UsesTolerance,
			PreservesOrder: o.PreservesOrder, Items: categories,
		})
	}

	sort.Slice(groups, func(i, j int) bool { return groups[i].Type < groups[j].Type })

	sources := mihomo.RuleProviderSources()
	sort.Strings(sources)

	behaviors := mihomo.RuleProviderBehaviors()
	formats := mihomo.RuleProviderFormats()

	rawFields := mihomo.FieldConstraints()
	fields := make(oas.ConfigSchemaOKFields, len(rawFields))

	for k, c := range rawFields {
		fc := oas.FieldConstraint{}
		if c.Required {
			fc.Required.SetTo(true)
		}

		if c.Min != nil {
			fc.Min.SetTo(*c.Min)
		}

		if c.Max != nil {
			fc.Max.SetTo(*c.Max)
		}

		if c.MinItems != nil {
			fc.MinItems.SetTo(*c.MinItems)
		}

		if c.MaxItems != nil {
			fc.MaxItems.SetTo(*c.MaxItems)
		}

		if c.MaxBytes != nil {
			fc.MaxBytes.SetTo(*c.MaxBytes)
		}

		if c.Pattern != "" {
			fc.Pattern.SetTo(c.Pattern)
		}

		fields[k] = fc
	}

	return oas.ConfigSchemaOK{
		Actions:       actions,
		RuleProvider:  oas.ConfigSchemaOKRuleProvider{Sources: sources, Behaviors: behaviors, Formats: formats},
		ProxyGroup:    oas.ConfigSchemaOKProxyGroup{Types: groups},
		Rules:         oas.ConfigSchemaOKRules{Types: rules},
		GeneratedKeys: mihomo.GeneratedKeys(),
		Fields:        fields,
	}
}

// categoryKeys returns the allowed reference categories as wire strings.
func categoryKeys() []string {
	cats := mihomo.PolicyCategories()
	out := make([]string, len(cats))

	for i, c := range cats {
		out[i] = string(c)
	}

	return out
}
