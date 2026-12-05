<?php
// Runs through the CLI inside the test container, outside the web root.
$_SERVER['HTTP_HOST'] = 'wordpress';
$_SERVER['REQUEST_URI'] = '/';
define('WP_INSTALLING', true);
require '/var/www/html/wp-load.php';
require_once ABSPATH . 'wp-admin/includes/upgrade.php';

if (!is_blog_installed()) {
    wp_install('Publishing test', 'admin', 'admin@example.test', false, '', wp_generate_password());
}
$user = username_exists('author') ?: wp_insert_user([
    'user_login' => 'author',
    'user_pass' => wp_generate_password(),
    'role' => 'author',
]);
if (is_wp_error($user)) {
    throw new RuntimeException($user->get_error_message());
}
$password = WP_Application_Passwords::create_new_application_password($user, ['name' => wp_generate_uuid4()]);
$category = term_exists('News', 'category') ?: wp_insert_term('News', 'category');
foreach ([$password, $category] as $result) {
    if (is_wp_error($result)) {
        throw new RuntimeException($result->get_error_message());
    }
}
echo json_encode([
    'user' => $user,
    'password' => $password[0],
    'uuid' => $password[1]['uuid'],
    'category' => (int) $category['term_id'],
], JSON_THROW_ON_ERROR);
