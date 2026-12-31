package daogext

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/rolandhe/daog"
)

// InsertNonZero 仅插入 ins 中非零值的字段，零值字段交由数据库默认值处理。
//
// 自增列始终不参与插入，插入成功后会将自增 ID 回填到 ins 对应字段。
// 指针类型字段只要非 nil 即视为已提供（即使指向的是零值）；Nilable 类型
// 只要 Valid 为 true 即视为已提供。
//
// 仅适用于非分表。分表场景请使用 InsertNonZeroWithTable 显式传入实际表名。
func InsertNonZero[T any](tc *daog.TransContext, meta *daog.TableMeta[T], ins *T) (int64, error) {
	if meta != nil && meta.ShardingFunc != nil {
		return 0, fmt.Errorf("daogext.InsertNonZero: 表 %s 配置了 ShardingFunc，请改用 InsertNonZeroWithTable 并显式指定分表名称", meta.Table)
	}
	if meta == nil {
		return 0, errors.New("daogext.InsertNonZero: meta 不能为空")
	}
	return InsertNonZeroWithTable(tc, meta, meta.Table, ins)
}

// InsertNonZeroWithTable 与 InsertNonZero 相同，但允许显式指定实际表名（用于分表）。
func InsertNonZeroWithTable[T any](tc *daog.TransContext, meta *daog.TableMeta[T], tableName string, ins *T) (int64, error) {
	if err := validateNonZeroArgs("InsertNonZero", tc, meta, ins); err != nil {
		return 0, err
	}
	if strings.TrimSpace(tableName) == "" {
		return 0, errors.New("daogext.InsertNonZero: tableName 不能为空")
	}

	// 与 daog.Insert 一致：先执行插入前回调，再自动填充字段。
	if daog.BeforeInsertCallback != nil {
		if err := daog.BeforeInsertCallback(tableName, ins); err != nil {
			return 0, err
		}
	}
	if err := batchAutoFillField(tc, ins, meta); err != nil {
		return 0, err
	}

	columns := nonZeroColumnsForInsert(meta, ins)
	sql, args := buildInsertNonZeroSQL(tableName, meta, ins, columns)

	if meta.AutoColumn == "" {
		return daog.ExecRawSQL(tc, sql, args...)
	}

	lastId, err := daog.ExecInsertWithAutoId(tc, sql, args...)
	if err != nil {
		return 0, err
	}
	field, ok := meta.LookupFieldFunc(meta.AutoColumn, ins, true).(*int64)
	if !ok {
		return 0, fmt.Errorf("daogext.InsertNonZero: 自增列 %s 对应的字段不是 *int64", meta.AutoColumn)
	}
	*field = lastId
	return 1, nil
}

// UpdateNonZero 仅更新 ins 中非零值的字段，根据主键匹配记录。
//
// 主键列取 meta.AutoColumn，若未配置则取 "id"；主键值必须非零，否则返回错误，
// 避免无条件更新全表。若除主键外没有非零字段，则不执行 SQL 并返回 0。
// 与 daog.Update 一致，配置了更新时填充（StampColumns 值包含 2）的列不会参与更新。
//
// 仅适用于非分表。分表场景请使用 UpdateNonZeroWithTable 显式传入实际表名。
func UpdateNonZero[T any](tc *daog.TransContext, meta *daog.TableMeta[T], ins *T) (int64, error) {
	if meta != nil && meta.ShardingFunc != nil {
		return 0, fmt.Errorf("daogext.UpdateNonZero: 表 %s 配置了 ShardingFunc，请改用 UpdateNonZeroWithTable 并显式指定分表名称", meta.Table)
	}
	if meta == nil {
		return 0, errors.New("daogext.UpdateNonZero: meta 不能为空")
	}
	return UpdateNonZeroWithTable(tc, meta, meta.Table, ins)
}

// UpdateNonZeroWithTable 与 UpdateNonZero 相同，但允许显式指定实际表名（用于分表）。
func UpdateNonZeroWithTable[T any](tc *daog.TransContext, meta *daog.TableMeta[T], tableName string, ins *T) (int64, error) {
	if err := validateNonZeroArgs("UpdateNonZero", tc, meta, ins); err != nil {
		return 0, err
	}
	if strings.TrimSpace(tableName) == "" {
		return 0, errors.New("daogext.UpdateNonZero: tableName 不能为空")
	}

	// 与 daog.Update 一致：先执行更新前回调，再校验主键，最后自动填充字段。
	if daog.BeforeUpdateCallback != nil {
		if err := daog.BeforeUpdateCallback(tableName, ins); err != nil {
			return 0, err
		}
	}

	pkColumn := meta.AutoColumn
	if pkColumn == "" {
		pkColumn = daog.TableIdColumnName
	}
	if !isNonZeroValue(meta.LookupFieldFunc(pkColumn, ins, true)) {
		return 0, fmt.Errorf("daogext.UpdateNonZero: 主键列 %s 的值不能为空", pkColumn)
	}

	if err := batchAutoFillField(tc, ins, meta); err != nil {
		return 0, err
	}

	columns := nonZeroColumnsForUpdate(meta, ins, pkColumn)
	if len(columns) == 0 {
		return 0, nil
	}

	sql, args := buildUpdateNonZeroSQL(tableName, meta, ins, pkColumn, columns)
	return daog.ExecRawSQL(tc, sql, args...)
}

func validateNonZeroArgs[T any](name string, tc *daog.TransContext, meta *daog.TableMeta[T], ins *T) error {
	if tc == nil {
		return fmt.Errorf("daogext.%s: tc 不能为空", name)
	}
	if meta == nil {
		return fmt.Errorf("daogext.%s: meta 不能为空", name)
	}
	if ins == nil {
		return fmt.Errorf("daogext.%s: ins 不能为空", name)
	}
	return nil
}

// nonZeroColumnsForInsert 选出需要插入的列：跳过自增列以及当前为零值的列。
func nonZeroColumnsForInsert[T any](meta *daog.TableMeta[T], ins *T) []string {
	columns := make([]string, 0, len(meta.Columns))
	for _, column := range meta.Columns {
		if meta.AutoColumn != "" && column == meta.AutoColumn {
			continue
		}
		if !isNonZeroValue(meta.LookupFieldFunc(column, ins, true)) {
			continue
		}
		columns = append(columns, column)
	}
	return columns
}

// nonZeroColumnsForUpdate 选出需要更新的列：跳过主键列、更新时由数据库填充的时间戳列以及当前为零值的列。
func nonZeroColumnsForUpdate[T any](meta *daog.TableMeta[T], ins *T, pkColumn string) []string {
	columns := make([]string, 0, len(meta.Columns))
	for _, column := range meta.Columns {
		if column == pkColumn {
			continue
		}
		if meta.StampColumns[column]&2 == 2 {
			continue
		}
		if !isNonZeroValue(meta.LookupFieldFunc(column, ins, true)) {
			continue
		}
		columns = append(columns, column)
	}
	return columns
}

// isNonZeroValue 判断字段是否被赋了非零值。
// LookupFieldFunc(point=true) 返回的是字段地址，因此先解引用一次得到字段值。
func isNonZeroValue(fieldPtr any) bool {
	if fieldPtr == nil {
		return false
	}
	rv := reflect.ValueOf(fieldPtr)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return false
	}
	// 字段本身是指针类型时，非 nil 即表示调用方显式提供了该字段。
	if rv.Kind() == reflect.Ptr {
		return !rv.IsNil()
	}
	if rv.CanInterface() {
		if z, ok := rv.Interface().(interface{ IsZero() bool }); ok {
			return !z.IsZero()
		}
	}
	return !rv.IsZero()
}

func buildInsertNonZeroSQL[T any](tableName string, meta *daog.TableMeta[T], ins *T, columns []string) (string, []any) {
	if len(columns) == 0 {
		return "insert into " + tableName + "() values ()", nil
	}

	holders := strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",")
	args := make([]any, 0, len(columns))
	for _, column := range columns {
		args = append(args, meta.LookupFieldFunc(column, ins, false))
	}
	sql := "insert into " + tableName + "(" + strings.Join(columns, ",") + ") values(" + holders + ")"
	return sql, args
}

func buildUpdateNonZeroSQL[T any](tableName string, meta *daog.TableMeta[T], ins *T, pkColumn string, columns []string) (string, []any) {
	setParts := make([]string, len(columns))
	args := make([]any, 0, len(columns)+1)
	for i, column := range columns {
		setParts[i] = column + "=?"
		args = append(args, meta.LookupFieldFunc(column, ins, false))
	}
	sql := "update " + tableName + " set " + strings.Join(setParts, ",") + " where " + pkColumn + "=?"
	args = append(args, meta.LookupFieldFunc(pkColumn, ins, false))
	return sql, args
}
