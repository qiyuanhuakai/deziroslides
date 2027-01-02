package pkgmanager

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
)

// Build materializes just one verified export. Only an explicit, outer-host
// approval may supply the generator executor. Scripts never choose the scope.
func (s *Session) Build(ctx context.Context, id string, input core.Object, scope string, executor dzsp.Executor) (core.Snapshot, error) {
	d, grants, err := s.authorization(id, input, scope, executor)
	if err != nil {
		return core.Snapshot{}, err
	}
	if d.Output == "records.v1" {
		return core.Snapshot{}, contract.Error("invalid_input", id, "use Convert for record generators")
	}
	engine := core.New()
	defer engine.Close()
	mount, err := s.Mount(ctx, engine, executor, scope, grants)
	if err != nil {
		return core.Snapshot{}, err
	}
	defer mount.Close()
	scene, err := engine.Build(ctx, d.Locked(), input)
	if err != nil {
		return core.Snapshot{}, err
	}
	defer scene.Close()
	return scene.Bake(ctx, core.Portable)
}

func (s *Session) authorization(id string, input core.Object, scope string, executor dzsp.Executor) (core.Descriptor, []dzsp.Grant, error) {
	d, err := s.Package.Describe(id)
	if err != nil {
		return core.Descriptor{}, nil, missing(id)
	}
	var grants []dzsp.Grant
	if d.Kind == "generator" {
		if !Enabled("generator") {
			return core.Descriptor{}, nil, contract.Error("execution_disabled", id, "generator execution is disabled")
		}
		if executor == nil {
			return core.Descriptor{}, nil, contract.Error("permission_denied", id, "this generator requires task authorization")
		}
		grant, err := s.Package.GrantFor(id, scope, input)
		if err != nil {
			return core.Descriptor{}, nil, err
		}
		grants = append(grants, grant)
	}

	return d, grants, nil
}

// Convert evaluates a typed record generator or declarative mapping. Its
// result is data checked against the declared output schema, never commands.
func (s *Session) Convert(ctx context.Context, id string, input core.Object, scope string, executor dzsp.Executor) (any, error) {
	d, grants, err := s.authorization(id, input, scope, executor)
	if err != nil {
		return nil, err
	}
	engine := core.New()
	defer engine.Close()
	mount, err := s.Mount(ctx, engine, executor, scope, grants)
	if err != nil {
		return nil, err
	}
	defer mount.Close()
	return engine.Convert(ctx, d.Locked(), input)
}
