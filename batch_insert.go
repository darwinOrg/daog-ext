package daogext

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rolandhe/daog"
	"github.com/rolandhe/daog/ttypes"
)

// BatchInsert 使用一条多值 INSERT 语句批量写入 insList，全程只执行一次数据库请求，
// 不会循环调用 daog 的单条 Insert。
//
// 仅适用于非分表。分表场景请使用 BatchInsertWithTable 显式传入实际表名。
// 若 meta.AutoColumn 非空，插入成功后会按 MySQL 自增连续分配规则回填每条记录的自增 ID。
func BatchInsert[T any](tc *daog.TransContext, meta *daog.TableMeta[T], insList []*T) (int64, error) {
	if meta != nil && meta.ShardingFunc != nil {
		return 0, fmt.Errorf("daogext.BatchInsert: 表 %s 配置了 ShardingFunc，请改用 BatchInsertWithTable 并显式指定分表名称", meta.Table)
	}
	if meta == nil {
		return 0, errors.New("daogext.BatchInsert: meta 不能为空")
	}
	return BatchInsertWithTable(tc, meta, meta.Table, insList)
}

// BatchInsertWithTable 与 BatchInsert 相同，但允许显式指定实际表名（用于分表）。
// 只执行一次 ExecContext，无论 insList 中有多少条记录。
func BatchInsertWithTable[T any](tc *daog.TransContext, meta *daog.TableMeta[T], tableName string, insList []*T) (int64, error) {
	if tc == nil {
		return 0, errors.New("daogext.BatchInsert: tc 不能为空")
	}
	if meta == nil {
		return 0, errors.New("daogext.BatchInsert: meta 不能为空")
	}
	if len(insList) == 0 {
		return 0, nil
	}
	if strings.TrimSpace(tableName) == "" {
		return 0, errors.New("daogext.BatchInsert: tableName 不能为空")
	}
	for i, ins := range insList {
		if ins == nil {
			return 0, fmt.Errorf("daogext.BatchInsert: 第 %d 条记录为空", i)
		}
	}

	// 与 daog 单条 Insert 一致：先执行插入前回调。
	if daog.BeforeInsertCallback != nil {
		for _, ins := range insList {
			if err := daog.BeforeInsertCallback(tableName, ins); err != nil {
				return 0, err
			}
		}
	}

	// 所有行共用一套列，因此只有全部行都排除某列时才真正排除。
	exclude := batchExcludeColumns(meta, insList)

	// 与 daog 单条 Insert 一致：执行 op_id 等字段的自动填充。
	for _, ins := range insList {
		if err := batchAutoFillField(tc, ins, meta); err != nil {
			return 0, err
		}
	}

	sql, args := buildBatchInsertSQL(tableName, insList, meta, exclude)

	// 关键：只在这里访问一次数据库，不按行循环执行。
	if meta.AutoColumn == "" {
		return daog.ExecRawSQL(tc, sql, args...)
	}

	lastId, err := daog.ExecInsertWithAutoId(tc, sql, args...)
	if err != nil {
		return 0, err
	}
	for i, ins := range insList {
		field, ok := meta.LookupFieldFunc(meta.AutoColumn, ins, true).(*int64)
		if !ok {
			return 0, fmt.Errorf("daogext.BatchInsert: 自增列 %s 对应的字段不是 *int64", meta.AutoColumn)
		}
		*field = lastId + int64(i)
	}
	return int64(len(insList)), nil
}

// batchExcludeColumns 计算批量插入时统一排除的列。
// meta.AutoColumn 始终排除；时间戳列仅在所有行都为零值时排除，
// 这样既保留非零行显式传入的时间，又与 daog 单条 Insert 的零值排除语义兼容。
func batchExcludeColumns[T any](meta *daog.TableMeta[T], insList []*T) map[string]int {
	exclude := make(map[string]int)
	if meta.AutoColumn != "" {
		exclude[meta.AutoColumn] = 1
	}
	if len(meta.StampColumns) == 0 {
		return exclude
	}

	for _, column := range meta.Columns {
		if meta.StampColumns[column]&1 != 1 {
			continue
		}
		allZero := true
		for _, ins := range insList {
			value, ok := meta.LookupFieldFunc(column, ins, true).(*ttypes.NormalDatetime)
			if !ok || !value.ToTimePointer().IsZero() {
				allZero = false
				break
			}
		}
		if allZero {
			exclude[column] = 1
		}
	}
	return exclude
}

// batchFieldExtractor 实现 daog.FieldPointExtractor，使 daog 的写入前回调可用于批量场景。
type batchFieldExtractor[T any] struct {
	ins  *T
	meta *daog.TableMeta[T]
}

func (e *batchFieldExtractor[T]) Extract(fieldName string) any {
	return e.meta.LookupFieldFunc(fieldName, e.ins, true)
}

func batchAutoFillField[T any](tc *daog.TransContext, ins *T, meta *daog.TableMeta[T]) error {
	if daog.ChangeFieldOfInsBeforeWrite == nil {
		return nil
	}
	return daog.ChangeFieldOfInsBeforeWrite(tc.ExtInfo, &batchFieldExtractor[T]{ins: ins, meta: meta})
}

// buildBatchInsertSQL 生成 insert into t(c1,c2) values (?,?),(?,?) 形式的语句与参数。
func buildBatchInsertSQL[T any](tableName string, insList []*T, meta *daog.TableMeta[T], exclude map[string]int) (string, []any) {
	columns := make([]string, 0, len(meta.Columns))
	for _, column := range meta.Columns {
		if exclude[column] != 1 {
			columns = append(columns, column)
		}
	}

	rowHolder := "(" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	rows := make([]string, len(insList))
	args := make([]any, 0, len(insList)*len(columns))
	for i, ins := range insList {
		rows[i] = rowHolder
		args = append(args, meta.ExtractFieldValues(ins, false, exclude)...)
	}

	sql := "insert into " + tableName + "(" + strings.Join(columns, ",") + ") values " + strings.Join(rows, ",")
	return sql, args
}
