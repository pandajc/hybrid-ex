package dao

import (
	"context"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Withdraw 常规提现单记录（withdraw_tab），字段说明见 service/trade-svr/sql/withdraw.sql
type Withdraw = model.WithdrawTab

// WithdrawDAO withdraw_tab 表访问接口。
// 状态机（consts.WithdrawStatus）：PENDING(0) → SUBMITTING(1) → SUBMITTED(2) →
// DONE(3) 终态；SUBMITTING/SUBMITTED → FAILED(4) 终态（提交失败，触发自动解冻）。
// 状态回写全部条件更新（仅期望的前置状态生效），事件消费与提交器并发写互不覆盖。
type WithdrawDAO interface {
	// InsertClaim 占位插入提现单（withdraw_id 主键）：冲突返回 inserted=false，
	// 调用方按重复请求处理（幂等）。事务内使用须传 tx 构造实例
	InsertClaim(ctx context.Context, w *Withdraw) (bool, error)
	// FindById 按提现单号查询（未找到返回 gorm.ErrRecordNotFound）
	FindById(ctx context.Context, withdrawId string) (*Withdraw, error)
	// FindSubmitPending 提交器扫描：待提交单（PENDING）按创建时间升序取一批
	FindSubmitPending(ctx context.Context, limit int) ([]*Withdraw, error)
	// MarkSubmitting 占单：PENDING → SUBMITTING（发交易前置位，防提交器崩溃重发
	// 双提），返回 false 说明已被占或状态已流转，调用方跳过
	MarkSubmitting(ctx context.Context, withdrawId string) (bool, error)
	// MarkSubmitted 提交确认：SUBMITTING → SUBMITTED（WaitMined 成功回写 tx hash）。
	// 返回 false 说明事件消费侧已先行置 DONE（终态不被覆盖），非错误
	MarkSubmitted(ctx context.Context, withdrawId string, txHash string) (bool, error)
	// MarkFailed 提交失败：SUBMITTING → FAILED（tx revert 终态，回填原因）
	MarkFailed(ctx context.Context, withdrawId string, txHash string, reason string) error
	// MarkDone 事件消费终态：SUBMITTING/SUBMITTED → DONE（Redis 实扣 + 流水已落库），
	// 返回 false 说明已是 DONE 或状态异常，调用方按重复消息跳过
	MarkDone(ctx context.Context, withdrawId string) (bool, error)
	// FindStuckSubmitting 卡单扫描：SUBMITTING 且 updated_at 早于 staleBefore 的单
	//（提交器崩溃/交易丢失，资金冻结卡住），告警人工处理
	FindStuckSubmitting(ctx context.Context, staleBefore time.Time, limit int) ([]*Withdraw, error)
}

type withdrawDAO struct {
	db *gorm.DB
}

var _ WithdrawDAO = (*withdrawDAO)(nil)

// NewWithdrawDAO 基于已建立的 gorm 连接（或事务 tx）构造 withdraw_tab 表 DAO；
// 事务内操作传 tx 构造实例
func NewWithdrawDAO(db *gorm.DB) WithdrawDAO {
	return &withdrawDAO{db: db}
}

func (d *withdrawDAO) InsertClaim(ctx context.Context, w *Withdraw) (bool, error) {
	now := time.Now()
	if w.CreatedAt.IsZero() {
		w.CreatedAt = now
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = now
	}
	// ON CONFLICT DO NOTHING：主键冲突不报错不中止事务，RowsAffected=0 即单已存在
	res := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(w)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *withdrawDAO) FindById(ctx context.Context, withdrawId string) (*Withdraw, error) {
	var w Withdraw
	if err := d.db.WithContext(ctx).
		Where("withdraw_id = ?", withdrawId).
		First(&w).Error; err != nil {
		return nil, err
	}
	return &w, nil
}

func (d *withdrawDAO) FindSubmitPending(ctx context.Context, limit int) ([]*Withdraw, error) {
	var rows []*Withdraw
	if err := d.db.WithContext(ctx).
		Where("status = ?", int16(consts.WithdrawStatusPending)).
		Order("created_at, withdraw_id").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (d *withdrawDAO) MarkSubmitting(ctx context.Context, withdrawId string) (bool, error) {
	res := d.db.WithContext(ctx).
		Model(&Withdraw{}).
		Where("withdraw_id = ? AND status = ?", withdrawId, int16(consts.WithdrawStatusPending)).
		Updates(map[string]any{
			"status":     int16(consts.WithdrawStatusSubmitting),
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *withdrawDAO) MarkSubmitted(ctx context.Context, withdrawId string, txHash string) (bool, error) {
	res := d.db.WithContext(ctx).
		Model(&Withdraw{}).
		Where("withdraw_id = ? AND status = ?", withdrawId, int16(consts.WithdrawStatusSubmitting)).
		Updates(map[string]any{
			"status":     int16(consts.WithdrawStatusSubmitted),
			"tx_hash":    txHash,
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *withdrawDAO) MarkFailed(ctx context.Context, withdrawId string, txHash string, reason string) error {
	res := d.db.WithContext(ctx).
		Model(&Withdraw{}).
		Where("withdraw_id = ? AND status = ?", withdrawId, int16(consts.WithdrawStatusSubmitting)).
		Updates(map[string]any{
			"status":      int16(consts.WithdrawStatusFailed),
			"tx_hash":     txHash,
			"fail_reason": reason,
			"updated_at":  time.Now(),
		})
	return res.Error
}

func (d *withdrawDAO) MarkDone(ctx context.Context, withdrawId string) (bool, error) {
	res := d.db.WithContext(ctx).
		Model(&Withdraw{}).
		Where("withdraw_id = ? AND status IN ?", withdrawId,
			[]int16{int16(consts.WithdrawStatusSubmitting), int16(consts.WithdrawStatusSubmitted)}).
		Updates(map[string]any{
			"status":     int16(consts.WithdrawStatusDone),
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *withdrawDAO) FindStuckSubmitting(ctx context.Context, staleBefore time.Time, limit int) ([]*Withdraw, error) {
	var rows []*Withdraw
	if err := d.db.WithContext(ctx).
		Where("status = ? AND updated_at < ?", int16(consts.WithdrawStatusSubmitting), staleBefore).
		Order("created_at").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
