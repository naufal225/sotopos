package com.kasir.sotopos.di

import com.kasir.sotopos.core.printer.MockReceiptPrinter
import com.kasir.sotopos.core.printer.ReceiptPrinter
import dagger.Binds
import dagger.Module
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
abstract class RepositoryModule {
    @Binds
    @Singleton
    abstract fun bindReceiptPrinter(impl: MockReceiptPrinter): ReceiptPrinter
}