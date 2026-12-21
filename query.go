package daogext

import (
	"github.com/darwinOrg/go-common/context"
	"github.com/darwinOrg/go-common/utils"
	"github.com/darwinOrg/go-logger"
	"github.com/rolandhe/daog"
)

func CountRaw(ctx *dgctx.DgContext, sql string, args ...any) (int64, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) (int64, error) {
		return CountRawByTc(ctx, tc, sql, args...)
	})
}

func CountRawByTc(ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) (int64, error) {
	scs, err := daog.QueryRawSQL(tc, func(ins *int64) []any {
		return []any{ins}
	}, sql, args...)
	if err != nil {
		dglogger.Errorf(ctx, "daog.QueryRawSQL error: %v", err)
		return 0, err
	}
	if len(scs) == 0 {
		return 0, nil
	}

	return *scs[0], nil
}

func QueryRawValue[T comparable](ctx *dgctx.DgContext, sql string, args ...any) (T, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) (T, error) {
		return QueryRawValueByTc[T](ctx, tc, sql, args...)
	})
}

func QueryRawValueByTc[T comparable](ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) (T, error) {
	scs, err := daog.QueryRawSQL(tc, func(ins *T) []any {
		return []any{ins}
	}, sql, args...)
	if err != nil {
		dglogger.Errorf(ctx, "daog.QueryRawSQL error: %v", err)
		return *new(T), err
	}
	if len(scs) == 0 || scs[0] == nil {
		return *new(T), nil
	}

	return *scs[0], nil
}

func QueryRawList[T any](ctx *dgctx.DgContext, sql string, args ...any) ([]*T, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) ([]*T, error) {
		return QueryRawListByTc[T](ctx, tc, sql, args...)
	})
}

func QueryRawListByTc[T any](ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) ([]*T, error) {
	list, err := daog.QueryRawSQL(tc, func(ins *T) []any {
		return utils.ReflectAllFieldValuePointers(ins)
	}, sql, args...)
	if err != nil {
		dglogger.Errorf(ctx, "daog.QueryRawSQL error: %v", err)
	}
	return list, err
}

func QueryRawOne[T any](ctx *dgctx.DgContext, sql string, args ...any) (*T, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) (*T, error) {
		return QueryRawOneByTc[T](ctx, tc, sql, args...)
	})
}

func QueryRawOneByTc[T any](ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) (*T, error) {
	list, err := QueryRawListByTc[T](ctx, tc, sql, args...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}

	return list[0], err
}
