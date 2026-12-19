# Assets

- `world.bin`: country shapes from [Natural Earth](https://www.naturalearthdata.com/) 1:50m
  Admin 0 countries (public domain), outer rings only, simplified to 0.02° and packed by
  `node tools/pack-world.js ne_50m_admin_0_countries.geojson world.bin 0.02`.
- `stations/*.webp`: renders of the Yandex Station models from the Дом с Алисой app.
- `plus.svg`: the Yandex Plus mark, as the Дом с Алисой app draws it.

The station renders and the Plus mark are Yandex's; they are used only to show the
user's own devices and subscription.
