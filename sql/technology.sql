/*
    OutCodes:
        -1: Success

        0: Record exists

        1: Record not found

        2: Db Error
*/

create table if not exists portfolio.technology (
    id int generated always as identity primary key,
    userId int not null,
    name varchar(255) not null,
    imageUrl varchar(255) not null,
    fallbackImageUrl varchar(255) not null,
    category smallint not null,
    visibility smallint not null default 1,
    updatedAt timestamptz not null default now()
);
create index if not exists idx_technology_userId on portfolio.technology(userId);

alter table portfolio.technology add column if not exists visibility smallint not null default 1;

do $$
begin
    if not exists (
        select 1 from pg_constraint
        where conrelid = 'portfolio.technology'::regclass and conname = 'technology_category_check'
    ) then
        alter table portfolio.technology add constraint technology_category_check check (category in (1, 2, 3, 4, 5, 8, 9, 10));
    end if;

    if not exists (
        select 1 from pg_constraint
        where conrelid = 'portfolio.technology'::regclass and conname = 'technology_visibility_check'
    ) then
        alter table portfolio.technology add constraint technology_visibility_check check (visibility in (1, 2, 3));
    end if;
end
$$;

create table if not exists portfolio.technology_project(
    technologyId int not null,
    projectId int not null,
    primary key(projectId, technologyId)
);
create index if not exists idx_technology_project_technologyId on portfolio.technology_project(technologyId);

create table if not exists portfolio.technology_experience(
    technologyId int not null,
    experienceId int not null,
    primary key(experienceId, technologyId)
);
create index if not exists idx_technology_experience_technologyId on portfolio.technology_experience(technologyId);

create or replace function portfolio.edit_technology(
    in p_id int, 
    in p_userId int, 
    in p_name varchar, 
    in p_imageUrl varchar, 
    in p_fallbackImageUrl varchar, 
    in p_category int, 
    in p_visibility int, 
    out outcode smallint
)
as $$
begin 
    if p_id > 0 then
        update portfolio.technology set name = p_name, imageUrl = p_imageUrl, fallbackImageUrl = p_fallbackImageUrl, category = p_category::smallint, visibility = p_visibility::smallint, updatedAt = now()
        where id = p_id and userId = p_userId;
        
        if not found then
            outcode := 1;
            return;
        end if;

    else
        insert into portfolio.technology (userId, name, imageUrl, fallbackImageUrl, category, visibility) values (p_userId, p_name, p_imageUrl, p_fallbackImageUrl, p_category::smallint, p_visibility::smallint);
    end if;
    outcode := -1;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

create or replace function portfolio.delete_technology(
    in p_id int, 
    in p_userId int, 
    out outcode smallint
) as $$
begin 
    perform 1 from portfolio.technology where id = p_id and userId = p_userId for update;
    if not found then
        outcode := 1;
        return;
    end if;

    delete from portfolio.technology_project where technologyId = p_id;
    delete from portfolio.technology_experience where technologyId = p_id;
    delete from portfolio.technology where id = p_id;
    outcode := -1;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

revoke all on table
    portfolio.technology, 
    portfolio.technology_project, 
    portfolio.technology_experience
from manager_service;

grant select on table
    portfolio.technology, 
    portfolio.technology_project, 
    portfolio.technology_experience
to manager_service;

revoke execute on function 
    portfolio.edit_technology(int, int, varchar, varchar, varchar, int, int),
    portfolio.delete_technology(int, int)
from public;

grant execute on function 
    portfolio.edit_technology(int, int, varchar, varchar, varchar, int, int),
    portfolio.delete_technology(int, int)
to manager_service;
