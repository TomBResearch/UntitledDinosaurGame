extends GutTest
## Rare drops in the client: the server decides what drops and whether it's rare; the client only
## announces rare_drop in the chat box.


func test_rare_drop_is_dispatched() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var rare := Proto.RareDrop.new()
	rare.item_id = "razor_sharp_tooth"
	rare.qty = 2
	var w := Proto.Writer.new()
	assert_true(Proto.encode_into(w, rare))
	assert_true(net.handle_frame(w.buf, 0.0))
	var got := get_signal_parameters(net, "rare_drop", 0)[0] as Proto.RareDrop
	assert_eq(got.item_id, "razor_sharp_tooth")
	assert_eq(got.qty, 2)


func test_rare_drop_text_names_the_item() -> void:
	var catalog := ItemCatalog.shared()
	assert_eq(ChatLog.rare_drop_text("razor_sharp_tooth", 1, catalog), "Rare drop: Razor-sharp tooth!")
	assert_eq(ChatLog.rare_drop_text("razor_sharp_tooth", 3, catalog), "Rare drop: 3 × Razor-sharp tooth!")
