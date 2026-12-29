package com.kasir.sotopos.feature.cashier

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.kasir.sotopos.core.util.MoneyFormatter

private const val IMAGE_BASE_URL = "http://10.0.2.2:8080"

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CashierScreen(
    viewModel: CashierViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    var showCartSheet by remember { mutableStateOf(false) }

    state.lastSuccess?.let { result ->
        AlertDialog(
            onDismissRequest = viewModel::onDismissSuccess,
            title = { Text("Transaksi Tersimpan") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text("No. Struk: ${result.receiptNumber}")
                    Text("Total: ${MoneyFormatter.formatRupiah(result.netAmount)}")
                    Text("Kembali: ${MoneyFormatter.formatRupiah(result.changeAmount)}")
                }
            },
            confirmButton = {
                TextButton(onClick = viewModel::onDismissSuccess) { Text("OK") }
            },
        )
    }

    BoxWithConstraints(
        modifier = Modifier
            .fillMaxSize()
            .safeDrawingPadding(),
    ) {
        val isWide = maxWidth >= 720.dp

        if (isWide) {
            Row(modifier = Modifier.fillMaxSize()) {
                MenuPane(
                    state = state,
                    columns = 3,
                    onSelectCategory = viewModel::onSelectCategory,
                    onSearchChange = viewModel::onSearchChange,
                    onAdd = viewModel::onAddItem,
                    onDecrement = viewModel::onDecrementItem,
                    modifier = Modifier.weight(0.6f).fillMaxHeight(),
                )
                CartPane(
                    state = state,
                    onOrderTypeChange = viewModel::onOrderTypeChange,
                    onAdd = viewModel::onAddItem,
                    onDecrement = viewModel::onDecrementItem,
                    onReceivedChange = viewModel::onReceivedAmountChange,
                    onExactAmount = viewModel::onExactAmount,
                    onCheckout = viewModel::onCheckout,
                    modifier = Modifier.weight(0.4f).fillMaxHeight(),
                )
            }
        } else {
            Column(modifier = Modifier.fillMaxSize()) {
                MenuPane(
                    state = state,
                    columns = 2,
                    onSelectCategory = viewModel::onSelectCategory,
                    onSearchChange = viewModel::onSearchChange,
                    onAdd = viewModel::onAddItem,
                    onDecrement = viewModel::onDecrementItem,
                    modifier = Modifier.weight(1f).fillMaxWidth(),
                )
                if (state.totalItems > 0) {
                    Surface(tonalElevation = 4.dp, modifier = Modifier.fillMaxWidth()) {
                        Button(
                            onClick = { showCartSheet = true },
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(12.dp)
                                .height(48.dp),
                        ) {
                            Text("Keranjang (${state.totalItems}) · ${MoneyFormatter.formatRupiah(state.totalAmount)}")
                        }
                    }
                }
            }
            if (showCartSheet) {
                ModalBottomSheet(onDismissRequest = { showCartSheet = false }) {
                    CartPane(
                        state = state,
                        onOrderTypeChange = viewModel::onOrderTypeChange,
                        onAdd = viewModel::onAddItem,
                        onDecrement = viewModel::onDecrementItem,
                        onReceivedChange = viewModel::onReceivedAmountChange,
                        onExactAmount = viewModel::onExactAmount,
                        onCheckout = {
                            viewModel::onCheckout.invoke()
                            showCartSheet = false
                        },
                        modifier = Modifier.fillMaxWidth().padding(bottom = 16.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun MenuPane(
    state: CashierUiState,
    columns: Int,
    onSelectCategory: (String?) -> Unit,
    onSearchChange: (String) -> Unit,
    onAdd: (String) -> Unit,
    onDecrement: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.padding(12.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text("Kasir SotoPOS", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            if (state.pendingSyncCount > 0) {
                Text(
                    text = "${state.pendingSyncCount} belum sync",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.tertiary,
                )
            }
        }

        Spacer(modifier = Modifier.height(8.dp))

        OutlinedTextField(
            value = state.searchQuery,
            onValueChange = onSearchChange,
            placeholder = { Text("Cari menu...") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        Spacer(modifier = Modifier.height(8.dp))

        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            item {
                FilterChip(
                    selected = state.selectedCategoryId == null,
                    onClick = { onSelectCategory(null) },
                    label = { Text("Semua") },
                )
            }
            items(state.categories, key = { it.id }) { cat ->
                FilterChip(
                    selected = state.selectedCategoryId == cat.id,
                    onClick = { onSelectCategory(cat.id) },
                    label = { Text(cat.name) },
                )
            }
        }

        Spacer(modifier = Modifier.height(8.dp))

        LazyVerticalGrid(
            columns = GridCells.Fixed(columns),
            contentPadding = PaddingValues(bottom = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier.weight(1f),
        ) {
            items(state.filteredProducts, key = { it.id }) { product ->
                val qty = state.cart[product.id] ?: 0
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column {
                        val imageModel = product.imageUrl?.let { url ->
                            if (url.startsWith("http")) url else IMAGE_BASE_URL + url
                        }
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .aspectRatio(4f / 3f),
                        ) {
                            if (imageModel != null) {
                                AsyncImage(
                                    model = imageModel,
                                    contentDescription = product.name,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize(),
                                )
                            }
                        }
                        Column(modifier = Modifier.padding(10.dp)) {
                            Text(
                                text = product.name,
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                text = MoneyFormatter.formatRupiah(product.price),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.primary,
                            )
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                IconButton(
                                    onClick = { onDecrement(product.id) },
                                    enabled = qty > 0,
                                    modifier = Modifier.size(32.dp),
                                ) {
                                    Icon(Icons.Default.Remove, contentDescription = "Kurangi")
                                }
                                Text(text = qty.toString(), style = MaterialTheme.typography.bodyMedium)
                                IconButton(
                                    onClick = { onAdd(product.id) },
                                    modifier = Modifier.size(32.dp),
                                ) {
                                    Icon(Icons.Default.Add, contentDescription = "Tambah")
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CartPane(
    state: CashierUiState,
    onOrderTypeChange: (String) -> Unit,
    onAdd: (String) -> Unit,
    onDecrement: (String) -> Unit,
    onReceivedChange: (String) -> Unit,
    onExactAmount: () -> Unit,
    onCheckout: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val productsById = remember(state.products) { state.products.associateBy { it.id } }

    Surface(tonalElevation = 1.dp, modifier = modifier) {
        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = state.orderType == "DINE_IN",
                    onClick = { onOrderTypeChange("DINE_IN") },
                    label = { Text("Dine In") },
                )
                FilterChip(
                    selected = state.orderType == "TAKEAWAY",
                    onClick = { onOrderTypeChange("TAKEAWAY") },
                    label = { Text("Takeaway") },
                )
            }

            HorizontalDivider()

            LazyColumn(
                modifier = Modifier.weight(1f, fill = false),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                items(state.cart.entries.toList(), key = { it.key }) { (productId, qty) ->
                    val product = productsById[productId] ?: return@items
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(product.name, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(
                                text = MoneyFormatter.formatRupiah(product.price * qty),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            IconButton(onClick = { onDecrement(productId) }, modifier = Modifier.size(32.dp)) {
                                Icon(Icons.Default.Remove, contentDescription = "Kurangi")
                            }
                            Text(qty.toString())
                            IconButton(onClick = { onAdd(productId) }, modifier = Modifier.size(32.dp)) {
                                Icon(Icons.Default.Add, contentDescription = "Tambah")
                            }
                        }
                    }
                }
            }

            HorizontalDivider()

            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                Text("Total", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                Text(
                    MoneyFormatter.formatRupiah(state.totalAmount),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = state.receivedAmountText,
                    onValueChange = onReceivedChange,
                    label = { Text("Uang Diterima (Rp)") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                )
                OutlinedButton(onClick = onExactAmount, enabled = state.totalAmount > 0) {
                    Text("Pas")
                }
            }

            if (state.receivedAmount >= state.totalAmount && state.totalAmount > 0) {
                Text(
                    text = "Kembalian: ${MoneyFormatter.formatRupiah(state.changeAmount)}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.primary,
                )
            }

            state.errorMessage?.let { msg ->
                Text(msg, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            }

            Button(
                onClick = onCheckout,
                enabled = !state.isSubmitting && state.cart.isNotEmpty(),
                modifier = Modifier.fillMaxWidth().height(48.dp),
            ) {
                Text(if (state.isSubmitting) "Menyimpan..." else "Bayar Tunai")
            }
        }
    }
}