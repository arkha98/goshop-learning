INSERT INTO products (id, name, category, description, price_cents, stock, image_emoji, created_at, updated_at)
VALUES
    ('gopher-mug', 'Gopher Ceramic Mug', 'Accessories', 'Matte cyan 350ml mug with classic Go Gopher illustration. Dishwasher safe.', 1850, 15, '☕', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('concurrency-tee', 'Channels & Goroutines Tee', 'Apparel', '100% combed cotton t-shirt celebrating ''Don''t communicate by sharing memory''.', 2900, 12, '👕', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('stdlib-handbook', 'Go Stdlib Field Guide', 'Books', 'Pocket reference covering net/http, sync, context, and io interfaces.', 3499, 8, '📘', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('mechanical-keycap', 'Go Blue Artisan Keycap', 'Hardware', 'PBT Cherry-profile ESC keycap in signature Go cyan.', 2400, 20, '⌨️', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('sticker-pack', 'Gopher Sticker Pack (10x)', 'Accessories', 'Weatherproof vinyl laptop stickers featuring 10 classic Gopher poses.', 899, 40, '🏷️', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('gopher-hoodie', 'Zero-Dependency Hoodie', 'Apparel', 'Heavyweight fleece hoodie built to compile in any weather.', 5800, 6, '🧥', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6))
ON DUPLICATE KEY UPDATE id = id;
