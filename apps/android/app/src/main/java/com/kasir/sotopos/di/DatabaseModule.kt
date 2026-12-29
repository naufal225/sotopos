package com.kasir.sotopos.di

import android.content.Context
import androidx.room.Room
import com.kasir.sotopos.data.local.SotoPosDatabase
import com.kasir.sotopos.data.local.dao.CatalogDao
import com.kasir.sotopos.data.local.dao.SyncDao
import com.kasir.sotopos.data.local.dao.TransactionDao
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {

    @Provides
    @Singleton
    fun provideDatabase(@ApplicationContext context: Context): SotoPosDatabase =
        Room.databaseBuilder(
            context,
            SotoPosDatabase::class.java,
            "sotopos.db",
        ).build()

    @Provides
    fun provideCatalogDao(db: SotoPosDatabase): CatalogDao = db.catalogDao()

    @Provides
    fun provideTransactionDao(db: SotoPosDatabase): TransactionDao = db.transactionDao()

    @Provides
    fun provideSyncDao(db: SotoPosDatabase): SyncDao = db.syncDao()
}