package harnesses

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type SyncPolicyItem struct {
	Entity      models.Entity
	Scope       models.PolicyScope
	ProjectRoot string
	Mode        models.VisibilityMode
}

type SyncPoliciesParams struct {
	Items          []SyncPolicyItem
	ProjectRoot    string
	ProjectionRoot string
}

type ResolveContextParams struct {
	ProjectRoot string
	Entities    []models.Entity
	Policies    []models.PolicyRule
}

type HarnessContextView struct {
	InstructionFiles  []string
	ActiveAutoSlugs   []string
	ActiveManualSlugs []string
	OffSlugs          []string
}

type HarnessAdapter interface {
	Descriptor() models.HarnessDescriptor
	DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error)
	DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error)
	SyncPolicies(ctx context.Context, params SyncPoliciesParams) error
	ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error)
	ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error)
}

type EntityConverter interface {
	CanConvert(kind models.EntityKind, target models.HarnessID) bool
	Convert(ctx context.Context, entity models.Entity, target models.HarnessID) ([]byte, string, error)
}

type Registry struct {
	mu       sync.RWMutex
	order    []models.HarnessID
	adapters map[models.HarnessID]HarnessAdapter
}

func NewRegistry(initial ...HarnessAdapter) *Registry {
	registry := &Registry{
		adapters: make(map[models.HarnessID]HarnessAdapter, len(initial)),
	}
	for _, adapter := range initial {
		registry.Register(adapter)
	}
	return registry
}

func (r *Registry) Register(adapter HarnessAdapter) {
	if adapter == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id := adapter.Descriptor().ID
	if _, exists := r.adapters[id]; !exists {
		r.order = append(r.order, id)
	}
	r.adapters[id] = adapter
}

func (r *Registry) Get(id models.HarnessID) (HarnessAdapter, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	adapter, exists := r.adapters[id]
	if !exists {
		return nil, fmt.Errorf("Get: %w: harness %q", models.ErrNotFound, id)
	}
	return adapter, nil
}

func (r *Registry) List() []HarnessAdapter {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]HarnessAdapter, 0, len(r.order))
	for _, id := range r.order {
		result = append(result, r.adapters[id])
	}
	return result
}

func (r *Registry) Descriptors() []models.HarnessDescriptor {
	adapters := r.List()
	descriptors := make([]models.HarnessDescriptor, 0, len(adapters))
	for _, adapter := range adapters {
		descriptors = append(descriptors, adapter.Descriptor())
	}
	sort.SliceStable(descriptors, func(i, j int) bool {
		return descriptors[i].ID < descriptors[j].ID
	})
	return descriptors
}
