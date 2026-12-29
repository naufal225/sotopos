package com.kasir.sotopos.data.remote

import com.kasir.sotopos.data.remote.dto.PairRequestDto
import com.kasir.sotopos.data.remote.dto.PairResponseDto
import com.kasir.sotopos.data.remote.dto.SyncPullRequestDto
import com.kasir.sotopos.data.remote.dto.SyncPullResponseDto
import com.kasir.sotopos.data.remote.dto.SyncPushRequestDto
import com.kasir.sotopos.data.remote.dto.SyncPushResponseDto
import kotlinx.serialization.Serializable
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST

@Serializable
data class HealthResponse(
    val status: String,
    val service: String,
)

interface SotoPosApi {
    @GET("healthz")
    suspend fun healthz(): HealthResponse

    @POST("api/v1/auth/pair")
    suspend fun pair(@Body request: PairRequestDto): PairResponseDto

    @POST("api/v1/sync/pull")
    suspend fun pull(@Body request: SyncPullRequestDto): SyncPullResponseDto

    @POST("api/v1/sync/push")
    suspend fun push(@Body request: SyncPushRequestDto): SyncPushResponseDto
}