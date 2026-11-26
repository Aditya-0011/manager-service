/*
    OutCodes:
        -1: Success

        0: Record exists

        1: Record not found

        2: Db Error
*/

create table if not exists portfolio.user (
    id int primary key,
    about text not null,
    coverImage varchar(250) not null,
    chatModel varchar(100) not null default '',
    updatedAt timestamptz not null default now()
);

create or replace function portfolio.edit_user(
    in p_id int, 
    in p_about text, 
    in p_coverImage varchar, 
    in p_chatModel varchar, 
    out outcode smallint
)
as $$
begin
    insert into portfolio.user (id, about, coverImage, chatModel) 
    values (p_id, p_about, p_coverImage, p_chatModel)
    on conflict (id) do update 
    set about = excluded.about, 
        coverImage = excluded.coverImage, 
        chatModel = excluded.chatModel, 
        updatedAt = now();
        
    outcode := -1;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

create or replace function portfolio.delete_user_data(
    in p_userId int,
    out outcode smallint
)
as $$
begin
    perform 1 from portfolio.user where id = p_userId for update;
    perform 1 from portfolio.experience where userId = p_userId order by id for update;
    perform 1 from portfolio.project where userId = p_userId order by id for update;
    perform 1 from portfolio.technology where userId = p_userId order by id for update;

    delete from portfolio.project_position
    where positionId in (
            select p.id from portfolio.position p
            join portfolio.experience e on e.id = p.experienceId
            where e.userId = p_userId)
       or projectId in (select id from portfolio.project where userId = p_userId);
    delete from portfolio.technology_project
    where projectId in (select id from portfolio.project where userId = p_userId)
       or technologyId in (select id from portfolio.technology where userId = p_userId);
    delete from portfolio.technology_experience
    where experienceId in (select id from portfolio.experience where userId = p_userId)
       or technologyId in (select id from portfolio.technology where userId = p_userId);
    delete from portfolio.position where experienceId in (select id from portfolio.experience where userId = p_userId);
    delete from portfolio.experience where userId = p_userId;
    delete from portfolio.project where userId = p_userId;
    delete from portfolio.technology where userId = p_userId;
    delete from portfolio.message where userId = p_userId;
    delete from portfolio.user where id = p_userId;

    outcode := -1;
exception
    when others then
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

create or replace function portfolio.list_user_ids()
returns table (userId int)
as $$
begin
    return query
    select u.id from portfolio.user u
    union
    select t.userId from portfolio.technology t
    union
    select p.userId from portfolio.project p
    union
    select e.userId from portfolio.experience e
    union
    select m.userId from portfolio.message m
    order by 1;
end;
$$ language plpgsql stable security definer set search_path = '';

revoke all on table
    portfolio.user
from manager_service;

grant select on table 
    portfolio.user
to manager_service;

revoke execute on function
    portfolio.edit_user(int, text, varchar, varchar),
    portfolio.delete_user_data(int),
    portfolio.list_user_ids()
from public;

grant execute on function
    portfolio.edit_user(int, text, varchar, varchar),
    portfolio.delete_user_data(int),
    portfolio.list_user_ids()
to manager_service;