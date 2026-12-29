package com.kasir.sotopos.data.sync

import android.content.Context
import androidx.hilt.work.HiltWorker
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import com.kasir.sotopos.data.repository.SyncRepository
import dagger.assisted.Assisted
import dagger.assisted.AssistedInject
import retrofit2.HttpException
import java.io.IOException

@HiltWorker
class SyncWorker @AssistedInject constructor(
    @Assisted appContext: Context,
    @Assisted params: WorkerParameters,
    private val syncRepository: SyncRepository,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        return syncRepository.pushAndPull().fold(
            onSuccess = { Result.success() },
            onFailure = { err ->
                when (err) {
                    is IOException -> Result.retry()
                    is HttpException -> if (err.code() >= 500 || err.code() == 429) Result.retry() else Result.failure()
                    else -> Result.failure()
                }
            },
        )
    }
}