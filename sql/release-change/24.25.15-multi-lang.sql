SET sql_safe_updates = 0;
UPDATE promotion AS p
    JOIN (
        SELECT p_inner.id, JSON_OBJECT(
                'Contents', JSON_OBJECTAGG(tls.abbreviation, JSON_OBJECT(
                        'Title', p_inner.title,
                        'ImageLink', p_inner.image_link,
                        'Description', p_inner.description
                ))) AS new_extra
        FROM promotion AS p_inner
                 JOIN terminal_lang_support AS tls ON p_inner.company_id = tls.company_id
        GROUP BY p_inner.id
    ) AS aggregated_data ON p.id = aggregated_data.id
SET p.extra = aggregated_data.new_extra
WHERE p.delete_time = 0 AND (p.extra IS NULL OR JSON_LENGTH(p.extra) = 0);
SET sql_safe_updates = 1;