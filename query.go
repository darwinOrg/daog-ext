package daogext

import (
	dgcoll "github.com/darwinOrg/go-common/collection"
	"github.com/darwinOrg/go-common/context"
	"github.com/darwinOrg/go-common/utils"
	"github.com/darwinOrg/go-logger"
	"github.com/rolandhe/daog"
)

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

func QueryRawValueList[T comparable](ctx *dgctx.DgContext, sql string, args ...any) ([]T, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) ([]T, error) {
		return QueryRawValueListByTc[T](ctx, tc, sql, args...)
	})
}

func QueryRawValueListByTc[T comparable](ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) ([]T, error) {
	list, err := daog.QueryRawSQL(tc, func(ins *T) []any {
		return []any{ins}
	}, sql, args...)
	if err != nil {
		dglogger.Errorf(ctx, "daog.QueryRawSQL error: %v", err)
		return nil, err
	}

	return dgcoll.FilterAndMapToList(list, func(t *T) bool {
		return t != nil
	}, func(t *T) T {
		return *t
	}), nil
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

func QueryRawOneValue[T comparable](ctx *dgctx.DgContext, sql string, args ...any) (T, error) {
	return ReadonlyWithResult(ctx, func(tc *daog.TransContext) (T, error) {
		return QueryRawOneValueByTc[T](ctx, tc, sql, args...)
	})
}

func QueryRawOneValueByTc[T comparable](ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) (T, error) {
	list, err := daog.QueryRawSQL(tc, func(ins *T) []any {
		return []any{ins}
	}, sql, args...)
	if err != nil {
		dglogger.Errorf(ctx, "daog.QueryRawSQL error: %v", err)
		return *new(T), err
	}
	if len(list) == 0 || list[0] == nil {
		return *new(T), nil
	}

	return *list[0], nil
}

func CountRaw(ctx *dgctx.DgContext, sql string, args ...any) (int64, error) {
	return QueryRawOneValue[int64](ctx, sql, args...)
}

func CountRawByTc(ctx *dgctx.DgContext, tc *daog.TransContext, sql string, args ...any) (int64, error) {
	return QueryRawOneValueByTc[int64](ctx, tc, sql, args...)
}
