-- УЛК-05: вес 29 рёбер в пределах этажа равен 1 при расстоянии 14–184.
-- Скрипт ставит вес, равный расстоянию между узлами, как у остальных рёбер.
--
-- Это НЕ миграция: tern его не видит, применяется вручную.
-- По умолчанию скрипт заканчивается ROLLBACK и ничего не меняет.
-- Чтобы применить, сделайте резервную копию таблицы и замените ROLLBACK на COMMIT:
--   pg_dump -t connections utmn_map > connections_backup.sql
--   psql -v ON_ERROR_STOP=1 -d utmn_map -f ulk05_fix_weights.sql
--
-- 20 из 29 рёбер ведёт к двери лестницы. Если вес 1 там задан намеренно,
-- удалите эти строки из списка и поправьте ожидаемое число строк ниже.

BEGIN;

CREATE TEMP TABLE edges_to_fix (from_id uuid, to_id uuid) ON COMMIT DROP;

INSERT INTO edges_to_fix (from_id, to_id)
VALUES
    ('48e7d8c7-38d6-48c1-b2f0-6ee595e27aad'::uuid, '1c094fe8-976e-4653-bfd7-aff851c00656'::uuid), -- 1 этаж: пересечение — 100, 24.8
    ('2c6e6d03-0e9c-4f89-bc48-91f6212a3cff'::uuid, '51d2e6c4-e9a5-41b7-9e96-c476c42840d9'::uuid), -- 1 этаж: пересечение — Лестница 1, 25.9
    ('f304e519-4f23-414f-9e67-bf17d3926528'::uuid, 'e7a37754-c1e4-49f6-97ec-bd2f173c5b61'::uuid), -- 1 этаж: пересечение — Лестница 7, 33.9
    ('b4ff019a-0a6c-486f-a8b3-e783837f8bc9'::uuid, '52058f74-5035-430e-9688-285c1ebcfc72'::uuid), -- 1 этаж: Лестница 3 — пересечение, 59.7
    ('ea40a3aa-6d0f-4aeb-8802-1a6fe0f7255d'::uuid, '33401cf0-f922-4324-ab6c-97b9fd293dc7'::uuid), -- 1 этаж: Лестница 8 — пересечение, 63.5
    ('a1d14f5f-46aa-4609-b3e2-4d66b3c0b731'::uuid, '52058f74-5035-430e-9688-285c1ebcfc72'::uuid), -- 1 этаж: Лестница 2 — пересечение, 64.2
    ('ba58f7a3-f9c8-4b3c-87a2-0dc1b49b429b'::uuid, 'feb7d7eb-261c-4339-b16e-4de83af2979e'::uuid), -- 1 этаж: Лестница 6 — пересечение, 67.5
    ('48149f3b-f527-4a8e-8fa5-eab34fc41da6'::uuid, '2be45762-fb61-4c6d-a3e5-73b0f0bffef6'::uuid), -- 1 этаж: пересечение — Лестница 4, 71.2
    ('f7f4c9cf-c6f1-4e77-91e9-5b40b2fa6937'::uuid, 'ef3cc24f-8c48-4875-a145-432a6ce653bc'::uuid), -- 1 этаж: Лестница 5 — пересечение, 97.1
    ('76d235ef-f7d1-46d2-9726-92811076fdac'::uuid, 'fa5a67e1-e6b1-44e2-971e-2df0757bfaf2'::uuid), -- 1 этаж: пересечение — пересечение, 103.8
    ('78b1f0f2-8ddb-4a5c-a720-9d06a15d48ad'::uuid, '1f60964a-cd60-4439-a867-2048ae28cf82'::uuid), -- 1 этаж: пересечение — IDK25, 159.2
    ('a48437b8-2122-49a2-9f90-f1d93144af79'::uuid, '2d416a1e-6f6e-43fb-8857-b6dc296f5747'::uuid), -- 1 этаж: IDK25 — пересечение, 159.2
    ('cbd57d41-6f5f-4c72-88d3-4fa95a4b4b1a'::uuid, '78b1f0f2-8ddb-4a5c-a720-9d06a15d48ad'::uuid), -- 1 этаж: Лестница 10 — пересечение, 173.3
    ('a6aa65f7-a5ea-403f-8d54-3f7f70008ad8'::uuid, 'fa5a67e1-e6b1-44e2-971e-2df0757bfaf2'::uuid), -- 1 этаж: пересечение — пересечение, 183.8
    ('20bf2014-7a0f-4d46-a859-5f2e7b8eb109'::uuid, '4e0978cc-8c05-489d-b4b3-559d155aaa1d'::uuid), -- 2 этаж: пересечение — Туалет (ШКН), 15.5
    ('57a2cb91-b8d3-40b0-a92b-7acbfe913582'::uuid, 'd6ec29c6-8c06-4d17-b546-63a875b5d554'::uuid), -- 2 этаж: Лестница 4 — пересечение, 22.8
    ('2c7bcaaa-4001-4fc5-9c6c-135fdbbf3f91'::uuid, '398c76bc-5804-4cdc-ac86-ae89dbfc31e8'::uuid), -- 2 этаж: Лестница 2 — пересечение, 52.2
    ('b1012034-92e6-4c5e-88a3-7f4b657ac763'::uuid, '398c76bc-5804-4cdc-ac86-ae89dbfc31e8'::uuid), -- 2 этаж: Лестница 3 — пересечение, 69.0
    ('e72f0b2b-9860-49ce-b17a-95a21652ba07'::uuid, 'df05b8e2-1129-4c3d-b937-0f5b56b15eaa'::uuid), -- 2 этаж: пересечение — Лестница 1, 78.4
    ('4fdc6794-8dd7-4a62-b09f-cfbf27f10a49'::uuid, 'e0fdf3e6-d14a-49e4-b2d3-9836ff047693'::uuid), -- 2 этаж: Лестница 5 — пересечение, 96.9
    ('8a7095cf-bf52-43bc-a8c3-eed09a22ff06'::uuid, '0e0d61cb-a717-41e1-afe1-8c25b61e6774'::uuid), -- 2 этаж: Лестница 6 — пересечение, 108.6
    ('f1b8597f-1d5a-4749-af93-0481164b6ee1'::uuid, 'c093dbbe-ed51-4fa7-b945-1f5bdc205e9f'::uuid), -- 3 этаж: пересечение — 300, 14.2
    ('536f6975-ad8d-4f17-9615-407e179588ea'::uuid, 'e1c2c171-519e-4dbe-a1ea-0fc56a2d1f91'::uuid), -- 3 этаж: пересечение — Лестница 2, 51.6
    ('f47781e6-993a-405e-b39d-7f99734ff87b'::uuid, '536f6975-ad8d-4f17-9615-407e179588ea'::uuid), -- 3 этаж: Лестница 3 — пересечение, 69.7
    ('671a3e96-b45e-42b1-a898-6568e6e84644'::uuid, 'dfe3c51a-76ae-4572-87f0-8e5a1b4d5e15'::uuid), -- 3 этаж: пересечение — Лестница 1, 77.3
    ('719a5d1d-a4f8-4e4d-ab90-5cb368ae96c5'::uuid, '2aba67f9-dea5-4a8b-99d0-780342b81e2b'::uuid), -- 4 этаж: пересечение — ToiletW, 17.3
    ('73001592-ab56-4324-a677-e86e4dfd7fe3'::uuid, 'e62a418e-b887-4e69-bd7f-a5cde0758801'::uuid), -- 4 этаж: ToiletM — пересечение, 17.3
    ('f0c91a2e-b169-413f-b6c1-4df2e4ff1a33'::uuid, 'cfb4a209-8a2c-4981-b0ae-e60936a4b80b'::uuid), -- 4 этаж: Лестница 2 — пересечение, 53.7
    ('d3a88b7f-3c8f-4a78-91b8-37e18db12a11'::uuid, '6e457d0e-9524-493d-9a96-38e135c6fb12'::uuid)  -- 4 этаж: Лестница 1 — пересечение, 77.0
;

DO $$
DECLARE
    expected CONSTANT int := 29;
    updated int;
BEGIN
    WITH nodes AS (
        SELECT id, x, y, floor_id FROM intersections
        UNION ALL
        SELECT d.id, d.x, d.y, o.floor_id FROM doors d JOIN objects o ON o.id = d.object_id
    )
    UPDATE connections c
    SET weight = sqrt((a.x - b.x) ^ 2 + (a.y - b.y) ^ 2)
    FROM edges_to_fix e
    JOIN nodes a ON a.id = e.from_id
    JOIN nodes b ON b.id = e.to_id AND b.floor_id = a.floor_id
    WHERE c.from_id = e.from_id AND c.to_id = e.to_id AND c.weight = 1;

    GET DIAGNOSTICS updated = ROW_COUNT;
    IF updated <> expected THEN
        RAISE EXCEPTION 'обновлено % рёбер вместо %: данные изменились, проверьте список', updated, expected;
    END IF;
END $$;

SELECT c.from_id, c.to_id, round(c.weight::numeric, 1) AS new_weight
FROM connections c JOIN edges_to_fix e USING (from_id, to_id)
ORDER BY new_weight;

ROLLBACK;

-- Вернуть прежние веса после COMMIT можно из резервной копии: у всех 29 рёбер вес был 1.
