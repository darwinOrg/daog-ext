package daogext

import (
	"sync"
	"time"

	"github.com/darwinOrg/go-common/context"
	dgsys "github.com/darwinOrg/go-common/sys"
	"github.com/darwinOrg/go-logger"
	"github.com/rolandhe/daog"
	"github.com/rolandhe/daog/ttypes"
)

var SqlContentExtDao = &sqlContentExtDao{}

type sqlContentExtDao struct{}

func (d *sqlContentExtDao) FindByCategory(tc *daog.TransContext, category string) ([]*SqlContent, error) {
	list, err := SqlContentDao.QueryListMatcherWithViewColumns(tc, daog.NewMatcher().Eq(SqlContentFields.Category, category),
		[]string{SqlContentFields.Id, SqlContentFields.SqlMd5})
	if err != nil {
		return nil, err
	}

	return list, nil
}

func (d *sqlContentExtDao) GetByCategoryAndSqlMd5(tc *daog.TransContext, category, sqlMd5 string) (*SqlContent, error) {
	sc, err := SqlContentDao.QueryOneMatcher(tc, daog.NewMatcher().Eq(SqlContentFields.Category, category).Eq(SqlContentFields.SqlMd5, sqlMd5))
	if err != nil {
		return nil, err
	}

	return sc, nil
}

func (d *sqlContentExtDao) Create(tc *daog.TransContext, sc *SqlContent) error {
	now := ttypes.NormalDatetime(time.Now())
	sc.CreatedAt = now

	_, err := SqlContentDao.Insert(tc, sc)
	if err != nil {
		return err
	}

	return nil
}

// BatchCreate 批量新建 SqlContent，底层仅执行一条多值 INSERT 语句，只访问一次数据库。
// 插入成功后每个对象的 Id 会被自动回填。
func (d *sqlContentExtDao) BatchCreate(tc *daog.TransContext, scList []*SqlContent) error {
	if len(scList) == 0 {
		return nil
	}

	now := ttypes.NormalDatetime(time.Now())
	for _, sc := range scList {
		sc.CreatedAt = now
	}

	_, err := BatchInsert(tc, SqlContentMeta, scList)
	return err
}

var sqlContentMap = sync.Map{}

func initSqlContent() {
	ctx := dgctx.SimpleDgContext()

	scList, err := ReadonlyWithResult(ctx, func(tc *daog.TransContext) ([]*SqlContent, error) {
		tc.LogSQL = false
		return SqlContentExtDao.FindByCategory(tc, dgsys.ServiceName)
	})
	if err != nil {
		dglogger.Warnf(ctx, "SqlContentExtDao.FindByCategory err: %v", err)
		return
	}
	if len(scList) == 0 {
		return
	}

	for _, sc := range scList {
		sqlContentMap.Store(sc.SqlMd5, sc.Id)
	}
}

func syncSqlContent(ctx *dgctx.DgContext, sqlMd5, content string) int64 {
	if sqlId, ok := sqlContentMap.Load(sqlMd5); ok {
		return sqlId.(int64)
	}

	sqlId, _ := WriteWithResult(ctx, func(tc *daog.TransContext) (int64, error) {
		tc.LogSQL = false
		sc, err := SqlContentExtDao.GetByCategoryAndSqlMd5(tc, dgsys.ServiceName, sqlMd5)
		if err != nil {
			return 0, err
		}
		if sc != nil {
			sqlContentMap.Store(sc.SqlMd5, sc.Id)
			return sc.Id, nil
		}

		sc = &SqlContent{
			Category: dgsys.ServiceName,
			SqlMd5:   sqlMd5,
			Content:  content,
		}
		err = SqlContentExtDao.Create(tc, sc)
		if err != nil {
			return 0, err
		}

		sqlContentMap.Store(sc.SqlMd5, sc.Id)
		return sc.Id, nil
	})
	return sqlId
}
