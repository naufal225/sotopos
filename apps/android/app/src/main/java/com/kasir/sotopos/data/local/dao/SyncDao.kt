package com.kasir.sotopos.data.local.dao

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Upsert
import com.kasir.sotopos.data.local.entity.AuditLogEntity
import com.kasir.sotopos.data.local.entity.SyncStateEntity
import com.kasir.sotopos.data.local.entity.VoidRequestEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface SyncDao {
    @Query("SELECT * FROM sync_state WHERE id = 1 LIMIT 1")
    fun observeSyncState(): Flow<SyncStateEntity?>

    @Query("SELECT * FROM sync_state WHERE id = 1 LIMIT 1")
    suspend fun getSyncState(): SyncStateEntity?

    @Upsert
    suspend fun upsertSyncState(state: SyncStateEntity)

    @Query("SELECT * FROM void_requests WHERE sync_status = 'PENDING' ORDER BY requested_at ASC LIMIT :limit")
    suspend fun getPendingVoidRequests(limit: Int = 100): List<VoidRequestEntity>

    @Query("SELECT * FROM audit_logs WHERE sync_status = 'PENDING' ORDER BY created_at_device ASC LIMIT :limit")
    suspend fun getPendingAuditLogs(limit: Int = 200): List<AuditLogEntity>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun upsertVoidRequest(req: VoidRequestEntity)

    @Query("UPDATE void_requests SET sync_status = :status WHERE id = :id")
    suspend fun updateVoidSyncStatus(id: String, status: String)

    @Query("UPDATE void_requests SET status = :status, review_note = :note, reviewed_at = :reviewedAt WHERE id = :id")
    suspend fun applyVoidUpdate(id: String, status: String, note: String?, reviewedAt: String?)

    @Query("UPDATE audit_logs SET sync_status = :status WHERE id = :id")
    suspend fun updateAuditSyncStatus(id: String, status: String)
}