package com.kasir.sotopos

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.kasir.sotopos.core.auth.TokenStore
import com.kasir.sotopos.feature.pairing.PairingScreen
import com.kasir.sotopos.ui.theme.SotoposTheme
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject


@AndroidEntryPoint
class MainActivity : ComponentActivity() {

    @Inject
    lateinit var tokenStore: TokenStore

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val startRoute = if (tokenStore.isPaired()) "cashier" else "pairing"
        setContent {
            SotoposTheme {
                Scaffold(modifier = Modifier.fillMaxSize()) { innerPadding ->
                    val navController = rememberNavController()
                    NavHost(navController = navController, startDestination = startRoute) {
                        composable("pairing") {
                            PairingScreen(
                                onPaired = {
                                    navController.navigate("cashier") {
                                        popUpTo("pairing") { inclusive = true }
                                    }
                                },
                            )
                        }
                        composable("cashier") {
                            // Sementara placeholder sampai Tahap 5 (CashierScreen) masuk
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .safeDrawingPadding(),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("Tablet berhasil di-pair & katalog tersimpan di Room!")
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun Greeting(name: String, modifier: Modifier = Modifier) {
    Text(
        text = "Hello $name!",
        modifier = modifier
    )
}

@Preview(showBackground = true)
@Composable
fun GreetingPreview() {
    SotoposTheme {
        Greeting("Android")
    }
}