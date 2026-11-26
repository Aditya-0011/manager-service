/*
    OutCodes:
        -1: Success

        0: Record exists

        1: Record not found

        2: Db Error
*/

create table if not exists portfolio.message (
    id uuid primary key default uuidv7(),
    userId int not null,
    name varchar(150) not null,
    email varchar(150) not null,
    messages varchar(500)[3],
    messages_count int not null default 1,
    createdAt timestamptz not null default now(),
    updatedAt timestamptz not null default now()
);

create unique index if not exists idx_message_userId_email on portfolio.message(userId, lower(email));
create index if not exists idx_message_userId_updatedAt_id on portfolio.message(userId, updatedAt desc, id desc);

create or replace function portfolio.add_message(
    in p_userId int,
    in p_name varchar,
    in p_email varchar,
    in p_message varchar,
    out outcode smallint
)
as $$
begin
    insert into portfolio.message as m (userId, name, email, messages, messages_count)
    values (p_userId, p_name, lower(btrim(p_email)), array[p_message], 1)
    on conflict (userId, lower(email)) do update
    set messages = array_append(m.messages, excluded.messages[1]),
        messages_count = m.messages_count + 1,
        updatedAt = now()
    where m.messages_count < 3;

    if found then
        outcode := -1;
    else
        outcode := 0;
    end if;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

create or replace function portfolio.delete_messages(
    in p_id uuid, 
    in p_userId int, 
    out outcode smallint
)
as $$
begin
    delete from portfolio.message where id = p_id and userId = p_userId;
    if found then
        outcode := -1;
    else
        outcode := 1;
    end if;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

revoke all on table 
    portfolio.message
from manager_service;

grant select on table 
    portfolio.message
to manager_service;

revoke execute on function 
    portfolio.add_message(int, varchar, varchar, varchar),
    portfolio.delete_messages(uuid, int)
from public;

grant execute on function 
    portfolio.add_message(int, varchar, varchar, varchar),
    portfolio.delete_messages(uuid, int)
to manager_service;