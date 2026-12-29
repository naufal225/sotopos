package com.kasir.sotopos.data.remote

import kotlinx.serialization.Serializable
import retrofit2.http.GET

@Serializable
data class HealthResponse(
    val status: String,
    val service: String,
)

interface SotoPosApi {
    @GET("healthz")
    suspend fun healthz(): HealthResponse
}