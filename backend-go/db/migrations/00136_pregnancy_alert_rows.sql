-- 00136_pregnancy_alert_rows.sql — the pregnancy_alert message_contents rows that only the pre-engine alert screen
-- read (D-216 follow-up). Data only, no schema change, no Laravel twin.
--
-- The pregnancy alerts are preg.* message rules since goose 00113: the engine decides with the rule's conditions and
-- the clinical config, and shows the rule's texts. Of the old rule rows only one value was still read: the
-- contractions_511 row's params.contact_phone (B-N5-09, the maternity unit's number the urgent alert dials). It moves
-- onto the rule (content.contact_phone, edited with the rule's texts); then every rule row goes. The legend row (the
-- level labels of the Alerts screen) is copy and stays.
-- +goose Up
UPDATE `message_rules` r
  JOIN (SELECT TRIM(JSON_UNQUOTE(JSON_EXTRACT(m.`payload`, '$.params.contact_phone'))) AS phone
          FROM `message_contents` m
          LEFT JOIN `languages` l ON l.`code` = m.`locale`
         WHERE m.`group` = 'pregnancy_alert' AND m.`item_key` = 'contractions_511'
           AND JSON_TYPE(JSON_EXTRACT(m.`payload`, '$.params.contact_phone')) = 'STRING'
           AND TRIM(JSON_UNQUOTE(JSON_EXTRACT(m.`payload`, '$.params.contact_phone'))) <> ''
         ORDER BY COALESCE(l.`is_default`, 0) DESC, m.`id`
         LIMIT 1) p
   SET r.`content` = JSON_SET(r.`content`, '$.contact_phone', p.phone)
 WHERE r.`rule_key` = 'preg.contractions_511';

DELETE FROM `message_contents` WHERE `group` = 'pregnancy_alert' AND `item_key` <> 'legend';

-- +goose Down
SELECT 1;
