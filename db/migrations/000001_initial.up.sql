CREATE TABLE categories (
    id INTEGER PRIMARY KEY, name TEXT NOT NULL, slug TEXT NOT NULL UNIQUE
);
CREATE TABLE products (
    id INTEGER PRIMARY KEY, category_id INTEGER NOT NULL REFERENCES categories(id),
    name TEXT NOT NULL, price TEXT NOT NULL, description TEXT NOT NULL, image TEXT NOT NULL
);
CREATE INDEX products_category ON products(category_id);

CREATE TABLE courses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL, duration TEXT NOT NULL, arranger TEXT NOT NULL,
    venue TEXT NOT NULL, notes TEXT NOT NULL
);
CREATE TABLE course_sessions (
    course_id INTEGER NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    position INTEGER NOT NULL, date TEXT NOT NULL, start_time TEXT NOT NULL,
    end_time TEXT, note TEXT NOT NULL,
    PRIMARY KEY (course_id, position)
);
CREATE INDEX session_dates ON course_sessions(course_id, date);
CREATE TABLE course_contacts (
    course_id INTEGER NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    position INTEGER NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('email','phone','link')),
    value TEXT NOT NULL, label TEXT NOT NULL,
    PRIMARY KEY (course_id, position)
);

CREATE TABLE web_sessions (token TEXT PRIMARY KEY, data BLOB NOT NULL, expiry REAL NOT NULL);
CREATE INDEX session_expiry ON web_sessions(expiry);
CREATE TABLE login_attempts (id INTEGER PRIMARY KEY, ip TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX attempts_by_ip ON login_attempts(ip, at);
CREATE TABLE initialization (source TEXT PRIMARY KEY);
