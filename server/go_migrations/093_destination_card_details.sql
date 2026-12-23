-- Messages never link to MUM, so its address can't reach a channel. The
-- {link} placeholder only held that address and is taken out of saved text.
ALTER TABLE notification_destinations DROP COLUMN link_to_mum;
UPDATE notification_destination_triggers SET title=replace(title,'{link}',''),message=replace(message,'{link}','')
 WHERE instr(coalesce(title,''),'{link}')>0 OR instr(coalesce(message,''),'{link}')>0;

-- The card now starts with a large poster and a summary; destinations still
-- on the earlier starting choice follow it.
UPDATE notification_destinations SET poster='large',summary=1 WHERE poster='small' AND summary=0 AND title_link='info';
