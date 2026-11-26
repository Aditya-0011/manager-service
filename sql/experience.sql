/*
    OutCodes:
        -1: Success

        0: Record exists

        1: Record not found

        2: Db Error

        3: Invalid reference

        4: Invalid positions
*/

/*
create table if not exists portfolio.technology_experience(
    technologyId int not null,
    experienceId int not null,
    primary key(experienceId, technologyId)
)
*/

/*
create table if not exists portfolio.project_position(
    projectId int not null,
    positionId int not null,
    primary key(positionId, projectId)
);
*/

create table if not exists portfolio.position(
    id int generated always as identity primary key,
    experienceId int not null,
    role varchar(150) not null,
    start varchar(100) not null,
    "end" varchar(100),
    workDone text not null
);
create index if not exists idx_position_experienceId on portfolio.position(experienceId);

create table if not exists portfolio.experience(
    id int generated always as identity primary key,
    userId int not null,
    company varchar(200) not null,
    start varchar(100) not null,
    "end" varchar(100),
    tenure varchar(100),
    updatedAt timestamptz not null default now()
);
create index if not exists idx_experience_userId on portfolio.experience(userId);

do $$
begin
    if not exists (select 1 from pg_type t join pg_namespace n on n.oid = t.typnamespace
                   where n.nspname = 'portfolio' and t.typname = 'position_create') then
        create type portfolio.position_create as(
    id int,
    role varchar(150),
    start varchar(100),
    "end" varchar(100),
    workDone text,
    projects int[]
        );
    end if;
end
$$;

create or replace function portfolio.edit_experience(
    in p_id int,
    in p_userId int,
    in p_company varchar,
    in p_positions portfolio.position_create[],
    in p_technologies int[], 
    out outcode smallint
) as $$
declare
    v_experience_id int;
    v_position_id int;
    pos portfolio.position_create;
    
    v_earliest_start date;
    v_latest_end date;
    v_final_end varchar := '';
    v_tenure varchar := '';
    
    v_parsed_start date;
    v_parsed_end date;
    v_display_end varchar;
    
    v_earliest_start_str varchar;
    v_latest_end_str varchar;
    
    v_interval interval;
    v_years int;
    v_months int;
    
    v_unique_projects int[];
    v_position_ids int[];
begin 
    if p_positions is null or cardinality(p_positions) = 0 then
        outcode := 4;
        return;
    end if;

    if p_id > 0 then
        perform 1 from portfolio.experience where id = p_id and userId = p_userId for update;
        if not found then
            outcode := 1;
            return;
        end if;
    end if;

    p_technologies := array(select distinct t_id from unnest(p_technologies) as t_id);

    if cardinality(p_technologies) > 0 then
        if (select count(*) from (select id from portfolio.technology where id = any(p_technologies) and userId = p_userId for key share) t) != cardinality(p_technologies) then
            outcode := 3;
            return;
        end if;
    end if;

    select array_agg(distinct p.id) into v_position_ids from unnest(p_positions) as p where p.id > 0;

    if (select count(*) from unnest(p_positions) as p where p.id > 0) != coalesce(cardinality(v_position_ids), 0) then
        outcode := 4;
        return;
    end if;
    
    if v_position_ids is not null and cardinality(v_position_ids) > 0 then
        if p_id <= 0 then
            outcode := 3;
            return;
        end if;
        if (select count(id) from portfolio.position where id = any(v_position_ids) and experienceId = p_id) != cardinality(v_position_ids) then
            outcode := 3;
            return;
        end if;
    end if;

    select array_agg(distinct proj_id) into v_unique_projects
    from unnest(p_positions) as p, unnest(p.projects) as proj_id;
    
    if v_unique_projects is not null and cardinality(v_unique_projects) > 0 then
        if (select count(*) from (select id from portfolio.project where id = any(v_unique_projects) and userId = p_userId for key share) pr) != cardinality(v_unique_projects) then
            outcode := 3;
            return;
        end if;
    end if;

    foreach pos in array p_positions loop
        if length(pos.start) = 7 and pos.start like '____-__' then
            v_parsed_start := (pos.start || '-01')::date;
        else
            v_parsed_start := pos.start::date;
        end if;
        
        if pos."end" is null or pos."end" = '' or pos."end" ilike 'present' then
            v_parsed_end := current_date;
            v_display_end := 'Present';
            v_final_end := 'Present';
        else
            if length(pos."end") = 7 and pos."end" like '____-__' then
                v_parsed_end := (pos."end" || '-01')::date;
            else
                v_parsed_end := pos."end"::date;
            end if;
            v_display_end := pos."end";

            if v_parsed_end < v_parsed_start then
                outcode := 4;
                return;
            end if;
        end if;
        
        if v_earliest_start is null or v_parsed_start < v_earliest_start then
            v_earliest_start := v_parsed_start;
            v_earliest_start_str := pos.start;
        end if;
        
        if v_latest_end is null or v_parsed_end > v_latest_end then
            v_latest_end := v_parsed_end;
            v_latest_end_str := pos."end";
        end if;
    end loop;
    
    if v_final_end != 'Present' then
        v_final_end := v_latest_end_str;
        
        select count(distinct to_char(m, 'YYYY-MM')) into v_months
        from (
            select generate_series(
                date_trunc('month', case when length(p.start) = 7 then (p.start || '-01')::date else p.start::date end),
                date_trunc('month', least(
                    case 
                        when p."end" is null or p."end" = '' or p."end" ilike 'present' then current_date 
                        when length(p."end") = 7 then (p."end" || '-01')::date 
                        else p."end"::date 
                    end,
                    current_date
                )),
                '1 month'::interval
            ) as m
            from unnest(p_positions) as p
        ) t;

        v_years := v_months / 12;
        v_months := v_months % 12;
        
        if v_years > 0 then
            v_tenure := v_years || case when v_years = 1 then ' yr ' else ' yrs ' end;
        end if;
        if v_months > 0 then
            v_tenure := v_tenure || v_months || case when v_months = 1 then ' mo' else ' mos' end;
        end if;
        v_tenure := trim(v_tenure);
    end if;

    if p_id > 0 then
        update portfolio.experience 
        set company = p_company, 
            start = v_earliest_start_str, 
            "end" = v_final_end, 
            tenure = v_tenure,
            updatedAt = now()
        where id = p_id and userId = p_userId;
        
        if not found then
            outcode := 1;
            return;
        end if;
        
        v_experience_id := p_id;

    else
        insert into portfolio.experience (userId, company, start, "end", tenure) 
        values (p_userId, p_company, v_earliest_start_str, v_final_end, v_tenure) 
        returning id into v_experience_id;
    end if;

    if p_id > 0 then
        delete from portfolio.project_position 
        where positionId in (
            select id from portfolio.position 
            where experienceId = v_experience_id 
            and id <> all( array(select p.id from unnest(p_positions) as p where p.id > 0) )
        );
        
        delete from portfolio.position 
        where experienceId = v_experience_id 
        and id <> all( array(select p.id from unnest(p_positions) as p where p.id > 0) );
    end if;

    foreach pos in array p_positions loop
        if pos."end" is null or pos."end" = '' or pos."end" ilike 'present' then
            v_display_end := 'Present';
        else
            v_display_end := pos."end";
        end if;
        
        if pos.id is null or pos.id <= 0 then
            insert into portfolio.position (experienceId, role, start, "end", workDone)
            values (v_experience_id, pos.role, pos.start, v_display_end, pos.workDone)
            returning id into v_position_id;
        else
            v_position_id := pos.id;
            update portfolio.position 
            set role = pos.role, start = pos.start, "end" = v_display_end, workDone = pos.workDone
            where id = v_position_id and experienceId = v_experience_id;

            if not found then
                raise exception 'position % not found in experience %', v_position_id, v_experience_id;
            end if;
            
            delete from portfolio.project_position where positionId = v_position_id;
        end if;
        
        if pos.projects is not null and array_length(pos.projects, 1) > 0 then
            insert into portfolio.project_position (positionId, projectId)
            select distinct v_position_id, t_id from unnest(pos.projects) as t_id;
        end if;
    end loop;
    
    delete from portfolio.technology_experience where experienceId = v_experience_id;
    
    if cardinality(p_technologies) > 0 then
        insert into portfolio.technology_experience (experienceId, technologyId)
        select v_experience_id, t_id from unnest(p_technologies) as t_id;
    end if;

    outcode := -1;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

create or replace function portfolio.delete_experience(
    in p_id int,
    in p_userId int,
    out outcode smallint
) as $$
begin 
    perform 1 from portfolio.experience where id = p_id and userId = p_userId for update;
    if not found then
        outcode := 1;
        return;
    end if;

    delete from portfolio.project_position where positionId in (select id from portfolio.position where experienceId = p_id);
    delete from portfolio.technology_experience where experienceId = p_id;
    delete from portfolio.position where experienceId = p_id;
    delete from portfolio.experience where id = p_id;
    outcode := -1;
exception 
    when others then 
        raise warning 'DB Error: %', sqlerrm;
        outcode := 2;
end;
$$ language plpgsql security definer set search_path = '';

revoke all on table 
    portfolio.position,
    portfolio.experience 
from manager_service;

grant select on table 
    portfolio.position,
    portfolio.experience
to manager_service;

revoke execute on function 
    portfolio.edit_experience(int, int, varchar, portfolio.position_create[], int[]),
    portfolio.delete_experience(int, int)
from public;

grant execute on function 
    portfolio.edit_experience(int, int, varchar, portfolio.position_create[], int[]),
    portfolio.delete_experience(int, int)
to manager_service;
