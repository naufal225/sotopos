package com.kasir.sotopos.data.local.dao

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import com.kasir.sotopos.data.local.entity.AuditLogEntity
import com.kasir.sotopos.data.local.entity.PaymentEntity
import com.kasir.sotopos.data.local.entity.TransactionEntity
import com.kasir.sotopos.data.local.entity.TransactionItemEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface TransactionDao {
    @Query("SELECT * FROM transactions ORDER BY created_at_device DESC")
    fun observeAllTransactions(): Flow<List<TransactionEntity>>

    @Query("SELECT * FROM transactions WHERE sync_status = 'PENDING' ORDER BY created_at_device ASC LIMIT :limit")
    suspend fun getPendingTransactions(limit: Int = 100): List<TransactionEntity>

    @Query("SELECT * FROM transaction_items WHERE transaction_id = :transactionId")
    suspend fun getItemsForTransaction(transactionId: String): List<TransactionItemEntity>

    @Query("SELECT * FROM payments WHERE transaction_id = :transactionId")
    suspend fun getPaymentsForTransaction(transactionId: String): List<PaymentEntity>

    @Query("SELECT COUNT(*) FROM transactions WHERE sync_status = 'PENDING'")
    fun observePendingCount(): Flow<Int>

    @Insert(onConflict = OnConflictStrategy.ABORT)
    suspend fun insertTransaction(tx: TransactionEntity)

    @Insert(onConflict = OnConflictStrategy.ABORT)
    suspend fun insertItems(items: List<TransactionItemEntity>)

    @Insert(onConflict = OnConflictStrategy.ABORT)
    suspend fun insertPayments(payments: List<PaymentEntity>)

    @Insert(onConflict = OnConflictStrategy.ABORT)
    suspend fun insertAuditLog(log: AuditLogEntity)

    @Transaction
    suspend fun insertCheckoutAtomic(
        tx: TransactionEntity,
        items: List<TransactionItemEntity>,
        payments: List<PaymentEntity>,
        auditLog: AuditLogEntity,
    ) {
        insertTransaction(tx)
        insertItems(items)
        insertPayments(payments)
        insertAuditLog(auditLog)
    }

    @Query("UPDATE transactions SET sync_status = :status, offline_flag = :flag, sync_error = :error WHERE id = :id")
    suspend fun updateSyncStatus(id: String, status: String, flag: String = "NONE", error: String? = null)
}