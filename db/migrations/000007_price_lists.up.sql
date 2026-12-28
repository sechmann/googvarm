CREATE TABLE price_lists (slug TEXT NOT NULL PRIMARY KEY, note TEXT NOT NULL);
CREATE TABLE price_categories (
    list_slug TEXT NOT NULL REFERENCES price_lists(slug) ON DELETE CASCADE,
    position INTEGER NOT NULL, name TEXT NOT NULL,
    PRIMARY KEY (list_slug, position)
);
CREATE TABLE price_items (
    list_slug TEXT NOT NULL, category INTEGER NOT NULL, position INTEGER NOT NULL,
    name TEXT NOT NULL, detail TEXT NOT NULL, amount TEXT NOT NULL, price TEXT NOT NULL,
    PRIMARY KEY (list_slug, category, position),
    FOREIGN KEY (list_slug, category) REFERENCES price_categories(list_slug, position) ON DELETE CASCADE
);

INSERT INTO price_lists SELECT 'garn', note FROM yarn_list;
INSERT INTO price_categories SELECT 'garn', position, name FROM yarn_categories;
INSERT INTO price_items SELECT 'garn', category, position, name, detail, amount, price FROM yarn_items;
DROP TABLE yarn_items;
DROP TABLE yarn_categories;
DROP TABLE yarn_list;

-- H26_skinnfellutstyr.docx
INSERT INTO price_lists VALUES ('prisliste-saueskinn', 'Høst 26 · Klipping av saueskinn + 150,-');
INSERT INTO price_categories (list_slug, position, name) VALUES
    ('prisliste-saueskinn', 0, 'Pelssau'),
    ('prisliste-saueskinn', 1, 'Grå trønder'),
    ('prisliste-saueskinn', 2, 'Brun/sort spæl, Blesesau'),
    ('prisliste-saueskinn', 3, 'Norsk kvit sau, Kvit spæl'),
    ('prisliste-saueskinn', 4, 'Norske babyskinn bleket/ubl.'),
    ('prisliste-saueskinn', 5, 'Villsau'),
    ('prisliste-saueskinn', 6, 'Andre skinn og emner'),
    ('prisliste-saueskinn', 7, 'Skinnfellutstyr');

INSERT INTO price_items (list_slug, category, position, name, detail, amount, price) VALUES
    ('prisliste-saueskinn', 0, 0, '<90-100 cm', '', '', '1850,-'),
    ('prisliste-saueskinn', 0, 1, '100-110 cm', '', '', '1980,-'),
    ('prisliste-saueskinn', 0, 2, '110-120 cm', '', '', '2100,-'),
    ('prisliste-saueskinn', 0, 3, '120-130 cm', '', '', '2295,-'),
    ('prisliste-saueskinn', 0, 4, '2. Sort', '', '', '1710,-'),
    ('prisliste-saueskinn', 1, 0, '<90-100 cm', '', '', '1630,-'),
    ('prisliste-saueskinn', 1, 1, '100-110 cm', '', '', '1750,-'),
    ('prisliste-saueskinn', 1, 2, '110-120 cm', '', '', '1840,-'),
    ('prisliste-saueskinn', 1, 3, '120-130 cm', '', '', '2000,-'),
    ('prisliste-saueskinn', 1, 4, '2. Sort', '', '', '1400,-'),
    ('prisliste-saueskinn', 2, 0, '<90-100 cm', '', '', '1380,-'),
    ('prisliste-saueskinn', 2, 1, '100-110 cm', '', '', '1470,-'),
    ('prisliste-saueskinn', 2, 2, '110-120 cm', '', '', '1550,-'),
    ('prisliste-saueskinn', 2, 3, '120-130 cm', '', '', '1640,-'),
    ('prisliste-saueskinn', 2, 4, '2. Sort', '', '', '1250,-'),
    ('prisliste-saueskinn', 3, 0, '<90-100 cm', '', '', '1140,-'),
    ('prisliste-saueskinn', 3, 1, '100-110 cm', '', '', '1260,-'),
    ('prisliste-saueskinn', 3, 2, '110-120 cm', '', '', '1350,-'),
    ('prisliste-saueskinn', 3, 3, '120-130 cm', '', '', '1490,-'),
    ('prisliste-saueskinn', 3, 4, '2. Sort', '', '', '1000,-'),
    ('prisliste-saueskinn', 4, 0, '<90-100 cm', '', '', '1050,-'),
    ('prisliste-saueskinn', 4, 1, '2. Sort', '', '', '950,-'),
    ('prisliste-saueskinn', 5, 0, '<90-100 cm', '', '', '1100,- -1390,-'),
    ('prisliste-saueskinn', 5, 1, '100-110 cm', '', '', '1500,-'),
    ('prisliste-saueskinn', 5, 2, '2. Sort', '', '', '900,- -1190,-'),
    ('prisliste-saueskinn', 6, 0, 'Gotlands får', '18mm, 36mm, uklipt', '', '2000,- - 3500,-'),
    ('prisliste-saueskinn', 6, 1, 'Spalt til såler', '', '', '80,-/par'),
    ('prisliste-saueskinn', 6, 2, 'Tøffel/ vantskinn med farget hudside', '', '', '900,- - 1600'),
    ('prisliste-saueskinn', 6, 3, 'Svinemokka til puter', '', '', '6,-/g'),
    ('prisliste-saueskinn', 6, 4, 'Geiteskinn', '', '', '350,- - 750,-'),
    ('prisliste-saueskinn', 6, 5, 'Emne til boa', '', '', '200-500,-/m'),
    ('prisliste-saueskinn', 6, 6, 'Kaninskinn', '', '', '375,-++'),
    ('prisliste-saueskinn', 6, 7, 'Beverskinn', '', '', '1800'),
    ('prisliste-saueskinn', 6, 8, 'Emne til pulsvanter', '', '', '250-400,-/par'),
    ('prisliste-saueskinn', 7, 0, 'Lintråd 40/3', 'stor spole hvit', '', '449,-'),
    ('prisliste-saueskinn', 7, 1, 'Lintråd 40/3', 'Liten spole', '', '39,-'),
    ('prisliste-saueskinn', 7, 2, 'Kniplelin', '', '', '75,-'),
    ('prisliste-saueskinn', 7, 3, 'Knapphullsilke', '', '', '56,-'),
    ('prisliste-saueskinn', 7, 4, 'Bivoks', '', '', '25,-'),
    ('prisliste-saueskinn', 7, 5, 'Skinnål nr. 5 (el. nr. 3, 7, 9)', '', '', '9,-'),
    ('prisliste-saueskinn', 7, 6, 'Vanlig synål, brodernål', '', '', '7,-'),
    ('prisliste-saueskinn', 7, 7, 'Fingerbøl', 'metall', '', '35,-/84,-'),
    ('prisliste-saueskinn', 7, 8, 'Fingerbøl', 'Silikon', '', '129,-'),
    ('prisliste-saueskinn', 7, 9, 'Fingerbøl', 'Skinn med metallplate', '', '235,-'),
    ('prisliste-saueskinn', 7, 10, 'Fingerbøl', 'Plast prym', '', '84,-'),
    ('prisliste-saueskinn', 7, 11, 'Liten spiss saks', '', '', ''),
    ('prisliste-saueskinn', 7, 12, 'Målbånd', '', '', ''),
    ('prisliste-saueskinn', 7, 13, 'Bløt blyant, 6B, 8B eller mer', '', '', '25,-'),
    ('prisliste-saueskinn', 7, 14, 'Kritt, hvit eller blå', '', '', '139,-'),
    ('prisliste-saueskinn', 7, 15, 'Buntmakerkniv m/ blad', '', '', '495,-'),
    ('prisliste-saueskinn', 7, 16, 'Blader til kniv', '', '', '5,-/2stk'),
    ('prisliste-saueskinn', 7, 17, 'Klyper i metall, div', '', '', '75,-'),
    ('prisliste-saueskinn', 7, 18, 'Klyper i plast', '', '', ''),
    ('prisliste-saueskinn', 7, 19, 'Knapper', '', '', ''),
    ('prisliste-saueskinn', 7, 20, 'Skinnremser', '', '', '7,- pr g'),
    ('prisliste-saueskinn', 7, 21, 'Trykking', '', '', '150,- pr skinn'),
    ('prisliste-saueskinn', 7, 22, 'Bok «vakre plagg av saueskinn»', '', '', '549,-');
