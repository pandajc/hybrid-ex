package dao

import (
	"context"
	"encoding/json"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettleBatch 上链结算批次记录（settle_batch_tab），字段说明见 service/trade-svr/sql/settle.sql
type SettleBatch = model.SettleBatchTab

// SettleBatchDAO settle_batch_tab 表访问接口：
// SettlementScanner 组批时写入 batchId → tradeIds 映射并提交上链（状态回写），
// SettleDoneConsumer 按 batchId反查成交列表执行链下终态处理
type SettleBatchDAO interface {
	// Insert 写入批次映射（batch_id 主键冲突忽略：同一批内容确定性生成同一 batchId，
	// 重复组批幂等）
	Insert(ctx context.Context, batch *SettleBatch) (bool, error)
	// FindByBatchId 按 batchId 反查批次（未找到返回 gorm.ErrRecordNotFound）
	FindByBatchId(ctx context.Context, batchId string) (*SettleBatch, error)
	// MarkSubmitted 批次置为已提交（tx 确认成功后回写；幂等：仅待提交状态更新）
	MarkSubmitted(ctx context.Context, batchId string, txHash string) error
	// MarkFailed 批次置为失败（tx revert 终态，告警人工排查；仅待提交状态更新）
	MarkFailed(ctx context.Context, batchId string, txHash string) error
}

type settleBatchDAO struct {
	db *gorm.DB
}

var _ SettleBatchDAO = (*settleBatchDAO)(nil)

// NewSettleBatchDAO 基于已建立的 gorm 连接（或事务 tx）构造 settle_batch_tab 表 DAO
func NewSettleBatchDAO(db *gorm.DB) SettleBatchDAO {
	return &settleBatchDAO{db: db}
}

func (d *settleBatchDAO) Insert(ctx context.Context, batch *SettleBatch) (bool, error) {
	if batch.CreatedAt.IsZero() {
		batch.CreatedAt = time.Now()
	}
	res := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(batch)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *settleBatchDAO) FindByBatchId(ctx context.Context, batchId string) (*SettleBatch, error) {
	var batch SettleBatch
	if err := d.db.WithContext(ctx).
		Where("batch_id = ?", batchId).
		First(&batch).Error; err != nil {
		return nil, err
	}
	return &batch, nil
}

// MarkSubmitted/MarkFailed 仅在待提交状态更新（防历史终态被并发回写覆盖）
func (d *settleBatchDAO) MarkSubmitted(ctx context.Context, batchId string, txHash string) error {
	return d.updateStatus(ctx, batchId, int16(consts.SettleBatchStatusSubmitted), txHash)
}

func (d *settleBatchDAO) MarkFailed(ctx context.Context, batchId string, txHash string) error {
	return d.updateStatus(ctx, batchId, int16(consts.SettleBatchStatusFailed), txHash)
}

func (d *settleBatchDAO) updateStatus(ctx context.Context, batchId string, status int16, txHash string) error {
	res := d.db.WithContext(ctx).
		Model(&SettleBatch{}).
		Where("batch_id = ? AND status = ?", batchId, int16(consts.SettleBatchStatusPrepared)).
		Updates(map[string]any{
			"status":  status,
			"tx_hash": txHash,
		})
	return res.Error
}

// ParseSettleBatchTradeIds 解析 settle_batch_tab.trade_ids（JSONB）为成交 ID 列表
func ParseSettleBatchTradeIds(raw string) (ids []int64, err error) {
	err = json.Unmarshal([]byte(raw), &ids)
	return ids, err
}
