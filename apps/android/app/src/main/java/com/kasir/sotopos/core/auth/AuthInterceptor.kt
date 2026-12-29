package com.kasir.sotopos.core.auth

import okhttp3.Interceptor
import okhttp3.Response
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class AuthInterceptor @Inject constructor(
    private val tokenStore: TokenStore,
) : Interceptor {

    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val path = original.url.encodedPath

        val isPublic = path == "/healthz" ||
                path == "/readyz" ||
                path == "/api/v1/auth/pair" ||
                path == "/api/v1/auth/refresh" ||
                path == "/api/v1/auth/login"

        if (isPublic) return chain.proceed(original)

        val token = tokenStore.getAccessToken()
        if (token.isNullOrBlank()) return chain.proceed(original)

        val authorized = original.newBuilder()
            .header("Authorization", "Bearer $token")
            .build()
        return chain.proceed(authorized)
    }
}