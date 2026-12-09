-- Schema for the shop.
CREATE TABLE users (
  id   INT PRIMARY KEY,
  name TEXT NOT NULL -- no ; here
);

CREATE UNIQUE INDEX idx_users_name ON users (name);

create or replace view active_users as
select * from users
where name <> ';';

CREATE FUNCTION add(a int, b int) RETURNS int AS $$
BEGIN
  RETURN a + b;
END;
$$ LANGUAGE plpgsql;
